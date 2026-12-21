package main

import (
	"crypto/sha256"
	"math"
	"os"
	"path/filepath"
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
	volCount  int
	byID      map[string]record
	volOf     map[string]string
	bySource  map[string]int
	docFreq   map[string]int
	docToks   map[string]map[string]bool
	avgDocLen float64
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
	vols map[string]cachedVol
	snap *vaultSnapshot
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
	ent := c.entries[ck]
	if ent != nil && ent.matchesDisk(vols) {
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
	snap, err := buildVaultSnapshot(vols, nextVols)
	if err != nil {
		return nil, err
	}
	c.entries[ck] = &cachedVaultEntry{vols: nextVols, snap: snap}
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

func buildVaultSnapshot(vols []string, loaded map[string]cachedVol) (*vaultSnapshot, error) {
	snap := &vaultSnapshot{
		volCount: len(vols),
		byID:     make(map[string]record),
		volOf:    make(map[string]string),
		bySource: make(map[string]int),
		docFreq:  make(map[string]int),
		docToks:  make(map[string]map[string]bool),
		seq:      make(map[string]int),
	}
	totalToks := 0
	for _, vp := range vols {
		base := filepath.Base(vp)
		for _, r := range loaded[vp].rows {
			id := r["id"]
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
	if len(snap.byID) > 0 {
		snap.avgDocLen = float64(totalToks) / float64(len(snap.byID))
	}
	return snap, nil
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
	var sum float64
	for t := range expQ {
		if !docToks[t] {
			continue
		}
		df := float64(snap.docFreq[t])
		idf := math.Log(1 + (nDocs-df+0.5)/(df+0.5))
		sum += idf * ((k1 + 1) / (1 + denomNorm))
	}
	if sum <= 0 {
		return 0
	}
	return 1.5 * (sum / (sum + 1.0))
}
