package main

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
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
	// hidden maps each forgotten ID still found in a volume (say, a restored
	// old copy) to those volume names. receiptErr: the receipt could not be read,
	// so nothing was checked.
	hidden     map[string][]string
	hiddenRows map[string][]record
	forgotten  *forgottenSet
	receiptErr bool
	byID       map[string]record
	volOf      map[string]string
	bySource   map[string]int
	docFreq    map[string]int
	hanFreq    map[rune]int // entries containing each Han character, see inEntry
	docToks    map[string]map[string]bool
	avgDocLen  float64
	// order lists every record ID once, volumes in name order then row order;
	// seq is the inverse. Old and new volumes alike have this order.
	order []string
	seq   map[string]int
	// updatedBy maps the short ID of a replaced entry to the update that
	// replaced it last, see updates.go.
	updatedBy map[string]string
}

type vaultCache struct {
	mu      sync.Mutex
	entries map[volCacheKey]*cachedVaultEntry
}

// errKeyOpensNothing: the key is the problem, not one file.
var errKeyOpensNothing = fmt.Errorf("现在这把钥匙打不开这里的任何一份记忆。多半是钥匙文件 owner.key 不是原来那把，记忆本身没有动。请把原来的钥匙放回来，或用抄下的任意两张恢复份额运行 key-recover。 / The key in use opens none of the memories here. Most likely owner.key is not the original one; the memories themselves are untouched. Put the original key back, or run key-recover with any two of your recovery shares. (%w)", errPrivate)

// errVolumeUnreadable names the one file that keeps the whole vault from
// opening. Nothing is skipped silently: a missing part must not look like
// "never said". Candidate wording (候选措辞).
type errVolumeUnreadable struct {
	name string
	err  error
}

func (e errVolumeUnreadable) Error() string {
	return "记忆文件夹里有一个文件打不开：" + e.name + "。它可能是用另一把钥匙锁的，或者没有同步完、没有下载完。别的记忆都还在，没有动。先把这个文件挪到别处（别删），就能照常使用。 / One file in the memory folder cannot be opened: " + e.name + ". It may be locked with another key, or not fully synced or downloaded. Everything else is still there, untouched. Move that file somewhere else (do not delete it) and this works again. (" + e.err.Error() + ")"
}

func (e errVolumeUnreadable) Unwrap() error { return e.err }

type cachedVaultEntry struct {
	vols     map[string]cachedVol
	receipts [2]os.FileInfo
	snap     *vaultSnapshot
}

// A changed receipt must rebuild the snapshot even when no volume changed.
func receiptStamp(dir string) [2]os.FileInfo {
	var out [2]os.FileInfo
	for i, name := range []string{forgetReceiptFile, legacyReceiptFile} {
		out[i], _ = os.Lstat(filepath.Join(dir, name))
	}
	return out
}

func sameStamp(a, b [2]os.FileInfo) bool {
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
			if !slices.ContainsFunc(vols, func(other string) bool { _, e := openMemory(other, key); return e == nil }) {
				return nil, errKeyOpensNothing
			}
			return nil, errVolumeUnreadable{filepath.Base(vp), err}
		}
		rows, err := decode(raw)
		if err != nil {
			return nil, errVolumeUnreadable{filepath.Base(vp), err}
		}
		nextVols[vp] = cachedVol{info: fi, rows: rows}
	}
	// A receipt that cannot be read does not lock the vault: it reads as before
	// and the notice says the check was skipped.
	forgotten, ferr := loadForgotten(dir, key)
	snap, err := buildVaultSnapshot(vols, nextVols, forgotten)
	if err != nil {
		return nil, err
	}
	snap.receiptErr = ferr != nil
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
		hidden:     make(map[string][]string),
		hiddenRows: make(map[string][]record),
		forgotten:  forgotten,
		volCount:   len(vols),
		byID:       make(map[string]record),
		volOf:      make(map[string]string),
		bySource:   make(map[string]int),
		docFreq:    make(map[string]int),
		hanFreq:    make(map[rune]int),
		docToks:    make(map[string]map[string]bool),
		seq:        make(map[string]int),
	}
	totalToks, seenHan := 0, map[rune]bool{}
	for _, vp := range vols {
		base := filepath.Base(vp)
		for _, r := range loaded[vp].rows {
			id := r["id"]
			// Check before the conflict test, so a stale copy cannot block reads.
			if forgotten.has(id) {
				if !slices.Contains(snap.hidden[id], base) {
					snap.hidden[id] = append(snap.hidden[id], base)
				}
				snap.hiddenRows[id] = append(snap.hiddenRows[id], r)
				continue
			}
			if prev, exists := snap.byID[id]; exists {
				merged, ok := mergeRecords(prev, r)
				if !ok {
					return nil, errDirConflict
				}
				snap.byID[id] = merged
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
			countHan(snap.hanFreq, seenHan, r["text"])
		}
	}
	if len(snap.byID) > 0 {
		snap.avgDocLen = float64(totalToks) / float64(len(snap.byID))
	}
	snap.orderConversationsByTime()
	snap.indexUpdates()
	return snap, nil
}

// orderConversationsByTime puts the records of one conversation (same conv and
// the same source file, each with a time) in the order they were written. Two
// exports of one conversation stay two groups: mixing them would cut each in half. A record whose time was added
// later by a re-import still sits where an older version stored it, in random
// node-ID order. Only the slots those records already hold are reused, so
// everything else keeps its place; equal times keep their stored order.
func (s *vaultSnapshot) orderConversationsByTime() {
	slots := map[string][]int{}
	for i, id := range s.order {
		r := s.byID[id]
		if _, err := time.Parse(timeLayout, r["time"]); err == nil && r["conv"] != "" {
			key := r["conv"] + "\x00" + r["source_sha256"]
			slots[key] = append(slots[key], i)
		}
	}
	for _, at := range slots {
		ids := make([]string, len(at))
		for n, i := range at {
			ids[n] = s.order[i]
		}
		sort.SliceStable(ids, func(a, b int) bool { return s.byID[ids[a]]["time"] < s.byID[ids[b]]["time"] })
		for n, i := range at {
			s.order[i] = ids[n]
			s.seq[ids[n]] = i
		}
	}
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
		if inEntry(docToks, text, t) {
			hit = append(hit, t)
		}
	}
	slices.Sort(hit)
	var sum float64
	for _, t := range hit {
		df := float64(snap.entriesWith(t))
		idf := math.Log(1 + (nDocs-df+0.5)/(df+0.5))
		w := 1.0
		if !qToks[t] {
			w = conceptHitWeight // 概念扩展来的命中，比正文直接出现查询词的命中轻
		}
		sum += w * idf * ((k1 + 1) / (1 + denomNorm))
	}
	if sum <= 0 {
		return 0
	}
	return 1.5 * (sum / (sum + 1.0))
}
