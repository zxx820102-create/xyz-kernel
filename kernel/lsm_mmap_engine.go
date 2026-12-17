package kernel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// lsmSnapshot is an immutable, lock-free view of all active mmap segments + tombstones.
// Readers load a single atomic.Pointer with ZERO mutexes, ZERO blocking during compaction!
type lsmSnapshot struct {
	segments   []*MmapZeroCopyIndex // newest first
	tombstones map[string]struct{}  // permanently forgotten keys (override older segments)
	memTable   map[string]uint32    // L0 active write buffer (docID)
	gen        uint64
}

// LSMMmapEngine implements a multi-segment Log-Structured Merge-Tree backed by zero-copy
// SHA-256-verified mmap segments, lock-free atomic snapshot readers, online multi-segment
// compaction, and tombstone-enforced permanent forgetting.
type LSMMmapEngine struct {
	dir     string
	writeMu sync.Mutex // serializes writers & compaction; NEVER blocks readers!
	snap    atomic.Pointer[lsmSnapshot]
	segSeq  uint64
	nextDoc uint32
	oldSegs []*MmapZeroCopyIndex // deferred cleanup on Close
}

// OpenLSMMmapEngine opens or initializes a multi-segment LSM+mmap engine in dir.
func OpenLSMMmapEngine(dir string) (*LSMMmapEngine, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	e := &LSMMmapEngine{dir: dir}
	e.snap.Store(&lsmSnapshot{
		tombstones: make(map[string]struct{}),
		memTable:   make(map[string]uint32),
		gen:        1,
	})
	return e, nil
}

// Put writes a key into the L0 MemTable using copy-on-write snapshot publication so
// concurrent readers remain 100% lock-free.
func (e *LSMMmapEngine) Put(key string) uint32 {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return 0
	}
	e.writeMu.Lock()
	defer e.writeMu.Unlock()

	cur := e.snap.Load()
	e.nextDoc++
	id := e.nextDoc

	newMem := make(map[string]uint32, len(cur.memTable)+1)
	for mk, mv := range cur.memTable {
		newMem[mk] = mv
	}
	newMem[k] = id

	// Re-inserting a key clears any prior tombstone
	newTombs := make(map[string]struct{}, len(cur.tombstones))
	for tk := range cur.tombstones {
		if tk != k {
			newTombs[tk] = struct{}{}
		}
	}

	e.snap.Store(&lsmSnapshot{
		segments:   cur.segments,
		tombstones: newTombs,
		memTable:   newMem,
		gen:        cur.gen + 1,
	})
	return id
}

// Forget records a permanent tombstone so the key becomes immediately invisible across
// MemTable and all historical mmap segments, and is physically purged on next compaction.
func (e *LSMMmapEngine) Forget(key string) {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return
	}
	e.writeMu.Lock()
	defer e.writeMu.Unlock()

	cur := e.snap.Load()
	newMem := make(map[string]uint32, len(cur.memTable))
	for mk, mv := range cur.memTable {
		if mk != k {
			newMem[mk] = mv
		}
	}
	newTombs := make(map[string]struct{}, len(cur.tombstones)+1)
	for tk := range cur.tombstones {
		newTombs[tk] = struct{}{}
	}
	newTombs[k] = struct{}{}

	e.snap.Store(&lsmSnapshot{
		segments:   cur.segments,
		tombstones: newTombs,
		memTable:   newMem,
		gen:        cur.gen + 1,
	})
}

// Get performs a 100% lock-free lookup across Tombstones -> L0 MemTable -> newest-to-oldest
// zero-copy mmap segments (protected by each segment's 8KB L1 Bloom filter).
func (e *LSMMmapEngine) Get(key string) (uint32, bool) {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return 0, false
	}
	s := e.snap.Load()
	if _, dead := s.tombstones[k]; dead {
		return 0, false
	}
	if id, ok := s.memTable[k]; ok {
		return id, true
	}
	for _, seg := range s.segments {
		if id, _, ok := seg.LookupZeroCopy(k); ok {
			return id, true
		}
	}
	return 0, false
}

// FlushSegment freezes the current L0 MemTable into an immutable, SHA-256-verified zero-copy
// mmap segment on disk and atomically swaps it into the active snapshot (0 read downtime).
func (e *LSMMmapEngine) FlushSegment() (string, error) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()

	cur := e.snap.Load()
	if len(cur.memTable) == 0 {
		return "", nil
	}
	tokens := make([]string, 0, len(cur.memTable))
	for k := range cur.memTable {
		tokens = append(tokens, k)
	}
	e.segSeq++
	segPath := filepath.Join(e.dir, fmt.Sprintf("seg_%06d.midx", e.segSeq))
	if err := BuildMmapIndexFile(segPath, tokens); err != nil {
		return "", err
	}
	seg, err := OpenMmapIndex(segPath, true)
	if err != nil {
		return "", err
	}

	newSegs := make([]*MmapZeroCopyIndex, 0, len(cur.segments)+1)
	newSegs = append(newSegs, seg) // newest first
	newSegs = append(newSegs, cur.segments...)

	e.snap.Store(&lsmSnapshot{
		segments:   newSegs,
		tombstones: cur.tombstones,
		memTable:   make(map[string]uint32),
		gen:        cur.gen + 1,
	})
	return segPath, nil
}

// CompactAll merges all live keys (excluding tombstoned/forgotten keys) into a single fresh
// zero-copy mmap segment on disk and atomically swaps the reader view with ZERO downtime.
func (e *LSMMmapEngine) CompactAll(liveCorpus []string) (string, int, error) {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()

	cur := e.snap.Load()
	survivors := make([]string, 0, len(liveCorpus)+len(cur.memTable))
	seen := make(map[string]struct{}, len(liveCorpus))

	addLive := func(raw string) {
		k := strings.ToLower(strings.TrimSpace(raw))
		if k == "" {
			return
		}
		if _, dead := cur.tombstones[k]; dead {
			return // physically purged during compaction!
		}
		if _, dup := seen[k]; dup {
			return
		}
		seen[k] = struct{}{}
		survivors = append(survivors, k)
	}
	for k := range cur.memTable {
		addLive(k)
	}
	for _, k := range liveCorpus {
		addLive(k)
	}

	e.segSeq++
	compPath := filepath.Join(e.dir, fmt.Sprintf("compacted_%06d.midx", e.segSeq))
	if err := BuildMmapIndexFile(compPath, survivors); err != nil {
		return "", 0, err
	}
	newSeg, err := OpenMmapIndex(compPath, true)
	if err != nil {
		return "", 0, err
	}

	// Keep old segments alive until Close so in-flight lock-free readers never segfault
	e.oldSegs = append(e.oldSegs, cur.segments...)

	e.snap.Store(&lsmSnapshot{
		segments:   []*MmapZeroCopyIndex{newSeg},
		tombstones: make(map[string]struct{}), // tombstones physically purged!
		memTable:   make(map[string]uint32),
		gen:        cur.gen + 1,
	})
	return compPath, len(survivors), nil
}

// SegmentCount returns the active number of mmap segments in the current lock-free snapshot.
func (e *LSMMmapEngine) SegmentCount() int {
	return len(e.snap.Load().segments)
}

// Close unmaps all active and retired mmap segments cleanly.
func (e *LSMMmapEngine) Close() error {
	e.writeMu.Lock()
	defer e.writeMu.Unlock()
	cur := e.snap.Load()
	var firstErr error
	for _, seg := range cur.segments {
		if err := seg.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for _, seg := range e.oldSegs {
		if err := seg.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	e.oldSegs = nil
	return firstErr
}
