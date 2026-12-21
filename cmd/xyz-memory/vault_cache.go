package main

import (
	"crypto/sha256"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type volCacheKey struct {
	dir     string
	keyHash [32]byte
}

type cachedVol struct {
	info os.FileInfo
	rows []record
}

// Replaced volumes can have the same size and timestamp as the old file.
func (v cachedVol) matches(info os.FileInfo) bool {
	return os.SameFile(v.info, info) && v.info.Size() == info.Size() && v.info.ModTime().Equal(info.ModTime())
}

type vaultSnapshot struct {
	volCount int
	// forgotten matches receipt rows; hidden maps each forgotten ID still
	// found in a volume (say, a restored old copy) to those volume names.
	forgotten  *forgottenSet
	hidden     map[string][]string
	unverified map[string]bool // hidden IDs whose hint needs resavedCaveat
	receiptErr bool
	// listDamaged: the volume list cannot be read; every forgotten ID is hidden everywhere.
	listDamaged bool
	byID        map[string]record
	volOf       map[string]string
	bySource    map[string]int
	docFreq     map[string]int
	docToks     map[string]map[string]bool
	avgDocLen   float64
	// order lists every record ID once, volumes in name order then row order;
	// seq is the inverse. Old and new volumes alike have this order.
	order []string
	seq   map[string]int
}

type vaultCache struct {
	mu      sync.Mutex
	entries map[volCacheKey]*cachedVaultEntry
}

type cachedVaultEntry struct {
	vols     map[string]cachedVol
	receipts [3]os.FileInfo
	snap     *vaultSnapshot
}

// A changed receipt must rebuild the snapshot even when no volume changed.
func receiptStamp(dir string) [3]os.FileInfo {
	var out [3]os.FileInfo
	for i, name := range []string{forgetReceiptFile, legacyReceiptFile, forgetVolumesFile} {
		out[i], _ = os.Lstat(filepath.Join(dir, name))
	}
	return out
}

func sameStamp(a, b [3]os.FileInfo) bool {
	for i := range a {
		if (a[i] == nil) != (b[i] == nil) || (a[i] != nil && !(cachedVol{info: a[i]}).matches(b[i])) {
			return false
		}
	}
	return true
}

var defaultVaultCache = &vaultCache{entries: map[volCacheKey]*cachedVaultEntry{}}

func (c *vaultCache) invalidate(dir string, key [32]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, volCacheKey{dir: filepath.Clean(dir), keyHash: sha256.Sum256(key[:])})
}

func (c *vaultCache) snapshot(dir string, key [32]byte) (*vaultSnapshot, error) {
	vols, err := listVaultVolumes(dir)
	if err != nil {
		return nil, err
	}
	ck := volCacheKey{dir: filepath.Clean(dir), keyHash: sha256.Sum256(key[:])}
	c.mu.Lock()
	defer c.mu.Unlock()
	stamp := receiptStamp(dir)
	ent := c.entries[ck]
	if ent != nil && ent.matchesDisk(vols) && sameStamp(ent.receipts, stamp) {
		return ent.snap, nil
	}
	nextVols := make(map[string]cachedVol, len(vols))
	for _, vp := range vols {
		fi, err := os.Lstat(vp)
		if err != nil {
			return nil, errPrivate
		}
		if ent != nil {
			if prev, ok := ent.vols[vp]; ok && prev.matches(fi) {
				nextVols[vp] = prev
				continue
			}
		}
		raw, err := openMemory(vp, key)
		if err != nil {
			return nil, err
		}
		rows, err := decode(raw)
		if err != nil {
			return nil, err
		}
		nextVols[vp] = cachedVol{info: fi, rows: rows}
	}
	// Reading still works when the receipt is damaged; the notice says the
	// check was skipped. forget itself refuses to run in that state.
	forgotten, damaged, ferr := loadForgottenForRead(dir, key)
	snap, err := buildVaultSnapshot(vols, nextVols, forgotten)
	if err != nil {
		return nil, err
	}
	snap.receiptErr, snap.listDamaged = ferr != nil, damaged
	c.entries[ck] = &cachedVaultEntry{vols: nextVols, receipts: stamp, snap: snap}
	return snap, nil
}

func (e *cachedVaultEntry) matchesDisk(vols []string) bool {
	if len(e.vols) != len(vols) {
		return false
	}
	for _, vp := range vols {
		prev, ok := e.vols[vp]
		if !ok {
			return false
		}
		fi, err := os.Lstat(vp)
		if err != nil || !prev.matches(fi) {
			return false
		}
	}
	return true
}

func buildVaultSnapshot(vols []string, loaded map[string]cachedVol, forgotten *forgottenSet) (*vaultSnapshot, error) {
	snap := &vaultSnapshot{
		forgotten:  forgotten,
		hidden:     make(map[string][]string),
		unverified: make(map[string]bool),
		volCount:   len(vols),
		byID:       make(map[string]record),
		volOf:      make(map[string]string),
		bySource:   make(map[string]int),
		docFreq:    make(map[string]int),
		docToks:    make(map[string]map[string]bool),
		seq:        make(map[string]int),
	}
	totalToks := 0
	for _, vp := range vols {
		base := filepath.Base(vp)
		fileHash := sync.OnceValues(func() (string, error) { return forgetFileHash(vp) })
		for _, r := range loaded[vp].rows {
			id := r["id"]
			// Check before the conflict test, so a stale copy cannot block reads.
			if forgotten.hides(id, fileHash) {
				if !slices.Contains(snap.hidden[id], base) {
					snap.hidden[id] = append(snap.hidden[id], base)
				}
				snap.unverified[id] = !forgotten.covers(id)
				continue
			}
			if prev, exists := snap.byID[id]; exists {
				if !sameRecord(prev, r) {
					return nil, errDirConflict
				}
				continue
			}
			snap.byID[id] = r
			snap.seq[id] = len(snap.order)
			snap.order = append(snap.order, id)
			snap.volOf[id] = base
			snap.bySource[r["source"]]++
			toks := tokenizeLocal(r["text"])
			snap.docToks[id] = toks
			totalToks += len(toks)
			for t := range toks {
				snap.docFreq[t]++
			}
		}
	}
	// A readable copy elsewhere (say, the note saved again) would be deleted
	// too by a forget aimed at the hidden one.
	for id := range snap.hidden {
		if snap.byID[id] != nil {
			snap.unverified[id] = true
		}
	}
	if len(snap.byID) > 0 {
		snap.avgDocLen = float64(totalToks) / float64(len(snap.byID))
	}
	return snap, nil
}

// hitBefore 是所有搜索入口（CLI、Studio、MCP）共用的唯一次序：分数高的在前；
// 同分按卷的封存时间新→旧（没有时间的旧卷排在有时间的后面）；再同则按 ID 升序。
func (s *vaultSnapshot) hitBefore(scoreA float64, idA string, scoreB float64, idB string) bool {
	if scoreA != scoreB {
		return scoreA > scoreB
	}
	ta, oka := s.timeOf(idA)
	tb, okb := s.timeOf(idB)
	if oka != okb {
		return oka
	}
	if oka && !ta.Equal(tb) {
		return ta.After(tb)
	}
	return idA < idB
}

func scoreBM25Record(q string, qToks, expQ map[string]bool, id string, text string, snap *vaultSnapshot) float64 {
	if len(snap.byID) <= 1 {
		return scoreFuzzyMatch(q, text)
	}
	if q == "" {
		return 1.0
	}
	if strings.Contains(strings.ToLower(text), q) {
		return 2.0
	}
	if len(qToks) == 0 {
		return 0
	}
	docToks := snap.docToks[id]
	if len(docToks) == 0 {
		return 0
	}
	const k1 = 1.2
	const b = 0.75
	nDocs := float64(len(snap.byID))
	avgLen := snap.avgDocLen
	if avgLen <= 0 {
		avgLen = 1
	}
	dl := float64(len(docToks))
	denomNorm := k1 * (1 - b + b*(dl/avgLen))
	// 浮点加法不满足结合律：命中的词先排序再累加，同样的正文、同样的查询分数逐位相同。
	var buf [16]string
	hit := buf[:0]
	for t := range expQ {
		if docToks[t] {
			hit = append(hit, t)
		}
	}
	slices.Sort(hit)
	var sum float64
	for _, t := range hit {
		df := float64(snap.docFreq[t])
		idf := math.Log(1 + (nDocs-df+0.5)/(df+0.5))
		sum += idf * ((k1 + 1) / (1 + denomNorm))
	}
	if sum <= 0 {
		return 0
	}
	return 1.5 * (sum / (sum + 1.0))
}
