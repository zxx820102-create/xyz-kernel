package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"sort"
	"sync"
)

// ContentBlobStore is a deduplicated, content-addressed storage pool (SHA-256 -> bytes).
// Identical files across 1,000+ parallel AI agent workspaces occupy only ONE physical copy.
type ContentBlobStore struct {
	// Independent edits take a shared lock. A fork, export or merge excludes
	// writes throughout this store's tree, including edits to grandparents.
	graph sync.RWMutex
	mu    sync.RWMutex
	blobs map[string][]byte
}

func NewContentBlobStore() *ContentBlobStore {
	return &ContentBlobStore{blobs: make(map[string][]byte)}
}

func (s *ContentBlobStore) Put(data []byte) string {
	sum := sha256.Sum256(data)
	id := hex.EncodeToString(sum[:])
	s.mu.RLock()
	_, exists := s.blobs[id]
	s.mu.RUnlock()
	if exists {
		return id
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	s.mu.Lock()
	s.blobs[id] = cp
	s.mu.Unlock()
	return id
}

func (s *ContentBlobStore) Get(hash string) ([]byte, bool) {
	s.mu.RLock()
	b, ok := s.blobs[hash]
	s.mu.RUnlock()
	return b, ok
}

// CoWLayer shares blobs. Reads inherit live parent changes. Conflict checks
// compare touched paths to the effective parent view captured at fork time.
// Parent, Store, Name and Author must not change after construction.
// Whiteouts mask inherited paths, without erasing the underlying bytes.
type CoWLayer struct {
	Name      string
	Author    string
	Parent    *CoWLayer
	Store     *ContentBlobStore
	mu        sync.RWMutex
	overlay   map[string]string   // path -> content SHA-256
	whiteouts map[string]struct{} // deleted / forgotten paths
	ancestor  *cowView            // immutable fork (or v2 import) baseline
}

// NewBaseCoWLayer creates a root immutable-friendly base workspace.
func NewBaseCoWLayer(name string, store *ContentBlobStore) *CoWLayer {
	return &CoWLayer{
		Name:      name,
		Author:    "genesis",
		Store:     store,
		overlay:   make(map[string]string),
		whiteouts: make(map[string]struct{}),
	}
}

// cowView stores only per-layer hash metadata. Shared parents are copied
// once during import, not flattened into every descendant.
type cowView struct {
	parent    *cowView
	overlay   map[string]string
	whiteouts map[string]struct{}
}

// Called on unpublished layers or with the store's graph lock held exclusively.
func captureCoWView(l *CoWLayer, cache map[*CoWLayer]*cowView) *cowView {
	if l == nil {
		return nil
	}
	if v := cache[l]; v != nil {
		return v
	}
	l.mu.RLock()
	v := &cowView{overlay: maps.Clone(l.overlay), whiteouts: maps.Clone(l.whiteouts)}
	l.mu.RUnlock()
	cache[l] = v
	v.parent = captureCoWView(l.Parent, cache)
	return v
}

func (v *cowView) hash(path string) (string, bool) {
	for ; v != nil; v = v.parent {
		if _, gone := v.whiteouts[path]; gone {
			return "", false
		}
		if h, ok := v.overlay[path]; ok {
			return h, true
		}
	}
	return "", false
}

// ForkZeroCopy copies ancestor hash metadata and shares content bytes.
func (l *CoWLayer) ForkZeroCopy(branchName, agentAuthor string) *CoWLayer {
	l.Store.graph.Lock()
	defer l.Store.graph.Unlock()
	anc := captureCoWView(l, make(map[*CoWLayer]*cowView))
	return &CoWLayer{
		Name:      branchName,
		Author:    agentAuthor,
		Parent:    l,
		Store:     l.Store,
		overlay:   make(map[string]string),
		whiteouts: make(map[string]struct{}),
		ancestor:  anc,
	}
}

// Write stores content in the deduplicated CAS pool and records only a 64-byte hash in this agent's overlay.
func (l *CoWLayer) Write(path string, data []byte) string {
	h := l.Store.Put(data)
	l.Store.graph.RLock()
	defer l.Store.graph.RUnlock()
	l.mu.Lock()
	l.overlay[path] = h
	delete(l.whiteouts, path)
	l.mu.Unlock()
	return h
}

// DeleteWhiteout marks a path as deleted/forgotten in this layer without mutating the parent.
func (l *CoWLayer) DeleteWhiteout(path string) {
	l.Store.graph.RLock()
	defer l.Store.graph.RUnlock()
	l.mu.Lock()
	delete(l.overlay, path)
	l.whiteouts[path] = struct{}{}
	l.mu.Unlock()
}

// Read resolves a path up the CoW layer chain, respecting whiteout tombstones.
func (l *CoWLayer) Read(path string) ([]byte, string, bool) {
	for cur := l; cur != nil; cur = cur.Parent {
		cur.mu.RLock()
		if _, dead := cur.whiteouts[path]; dead {
			cur.mu.RUnlock()
			return nil, "", false
		}
		if h, ok := cur.overlay[path]; ok {
			cur.mu.RUnlock()
			data, found := cur.Store.Get(h)
			return data, h, found
		}
		cur.mu.RUnlock()
	}
	return nil, "", false
}

// MergeResult reports the outcome of a 3-way fail-closed merge of parallel agent branches.
type MergeResult struct {
	MergedPaths   []string `json:"merged_paths"`
	ConflictPaths []string `json:"conflict_paths"`
	Merged        bool     `json:"merged"`
	RejectReason  string   `json:"reject_reason,omitempty"`
}

func compatibleBranches(base, a, b *CoWLayer) bool {
	return base != nil && a != nil && b != nil && base.Store != nil &&
		a != b && a != base && b != base &&
		a.Parent == base && b.Parent == base && a.Store == base.Store && b.Store == base.Store &&
		a.ancestor != nil && b.ancestor != nil
}

// MergeParallelBranches performs a deterministic, fail-closed 3-way merge of two parallel agent
// branches (a, b) into their shared base, enforcing:
//  1. Non-author verification: verifier MUST NOT be a.Author or b.Author.
//  2. Zero silent overwrite: if both agents modified the exact same path to different hashes
//     (or one edited and one deleted), the merge fails closed and reports ConflictPaths.
func MergeParallelBranches(base, a, b *CoWLayer, verifier string) MergeResult {
	if !compatibleBranches(base, a, b) {
		return MergeResult{RejectReason: "ERR_MERGE_REQUIRES_DIRECT_SIBLINGS"}
	}
	base.Store.graph.Lock()
	defer base.Store.graph.Unlock()
	if verifier == "" || verifier == a.Author || verifier == b.Author {
		return MergeResult{
			Merged:       false,
			RejectReason: "ERR_NON_AUTHOR_VERIFIER_REQUIRED",
		}
	}

	a.mu.RLock()
	b.mu.RLock()
	defer a.mu.RUnlock()
	defer b.mu.RUnlock()

	touched := make(map[string]struct{})
	for p := range a.overlay {
		touched[p] = struct{}{}
	}
	for p := range a.whiteouts {
		touched[p] = struct{}{}
	}
	for p := range b.overlay {
		touched[p] = struct{}{}
	}
	for p := range b.whiteouts {
		touched[p] = struct{}{}
	}

	var conflicts []string
	var merged []string
	type action struct {
		path   string
		delete bool
		hash   string
	}
	var plan []action

	baseCurrent := captureCoWView(base, make(map[*CoWLayer]*cowView))

	for p := range touched {
		aHash, aEdit := a.overlay[p]
		_, aDel := a.whiteouts[p]
		bHash, bEdit := b.overlay[p]
		_, bDel := b.whiteouts[p]

		aTouched := aEdit || aDel
		bTouched := bEdit || bDel

		if a.diverged(p, baseCurrent) || b.diverged(p, baseCurrent) {
			conflicts = append(conflicts, p)
			continue
		}

		if aTouched && bTouched {
			// Convergent identical change is safe; divergent change is a hard conflict!
			if aDel && bDel {
				plan = append(plan, action{path: p, delete: true})
				merged = append(merged, p)
			} else if aEdit && bEdit && aHash == bHash {
				plan = append(plan, action{path: p, hash: aHash})
				merged = append(merged, p)
			} else {
				conflicts = append(conflicts, p)
			}
		} else if aTouched {
			plan = append(plan, action{path: p, delete: aDel, hash: aHash})
			merged = append(merged, p)
		} else if bTouched {
			plan = append(plan, action{path: p, delete: bDel, hash: bHash})
			merged = append(merged, p)
		}
	}

	sort.Strings(conflicts)
	sort.Strings(merged)
	if len(conflicts) > 0 {
		return MergeResult{
			ConflictPaths: conflicts,
			Merged:        false,
			RejectReason:  fmt.Sprintf("ERR_THREE_WAY_CONFLICT:%d", len(conflicts)),
		}
	}

	base.mu.Lock()
	for _, act := range plan {
		if act.delete {
			delete(base.overlay, act.path)
			base.whiteouts[act.path] = struct{}{}
		} else {
			base.overlay[act.path] = act.hash
			delete(base.whiteouts, act.path)
		}
	}
	base.mu.Unlock()

	return MergeResult{
		MergedPaths: merged,
		Merged:      true,
	}
}

// A parent change conflicts only when a child touched the same effective
// path and the desired result differs from the current parent value.
func (l *CoWLayer) diverged(p string, current *cowView) bool {
	hash, write := l.overlay[p]
	_, del := l.whiteouts[p]
	if !write && !del {
		return false
	}
	now, present := current.hash(p)
	then, existed := l.ancestor.hash(p)
	if present == existed && now == then {
		return false
	}
	if del {
		return present
	}
	return !present || hash != now
}

// The v2 format has no field for a historical fork point. Reject unresolved
// conflicts before writing instead of treating newer parent data as the baseline.
func checkCoWExport(layers []*CoWLayer, store *ContentBlobStore) error {
	cache := make(map[*CoWLayer]*cowView)
	for _, l := range layers {
		if l == nil || l.Store != store {
			return fmt.Errorf("ERR_XYZ_LAYER_STORE")
		}
		if l.Parent == nil {
			continue
		}
		if l.ancestor == nil || l.Parent.Store != store {
			return fmt.Errorf("ERR_XYZ_MISSING_ANCESTOR")
		}
		cur := captureCoWView(l.Parent, cache)
		for p := range l.overlay {
			if l.diverged(p, cur) {
				return fmt.Errorf("ERR_XYZ_STALE_BRANCH:%s", l.Name)
			}
		}
		for p := range l.whiteouts {
			if l.diverged(p, cur) {
				return fmt.Errorf("ERR_XYZ_STALE_BRANCH:%s", l.Name)
			}
		}
	}
	return nil
}
