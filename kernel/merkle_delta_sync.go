package kernel

import (
	"crypto/sha256"
	"sort"
)

// FastMerkleTrie indexes keys into a 3-level 16-ary prefix trie (root -> 16 level-1 -> 256 level-2 -> 4096 level-3)
// so PrefixHash & delta reconciliation run in microseconds even at 100,000+ keys!
type FastMerkleTrie struct {
	buckets [4096][]string // indexed by first 12 bits (3 hex nibbles) of SHA-256(key)
	items   map[string][]byte
	digests map[string][32]byte
	l3Hash  [4096][32]byte
	l2Hash  [256][32]byte
	l1Hash  [16][32]byte
	root    [32]byte
	dirty   [4096]bool
	anyDirt bool
}

func NewFastMerkleTrie() *FastMerkleTrie {
	return &FastMerkleTrie{
		items:   make(map[string][]byte),
		digests: make(map[string][32]byte),
	}
}

func bucketOf(key string) (int, [32]byte) {
	kh := sha256.Sum256([]byte(key))
	idx := (int(kh[0]) << 4) | int(kh[1]>>4) // 12 bits: 0..4095
	return idx, kh
}

func (t *FastMerkleTrie) Put(key string, val []byte) {
	b, _ := bucketOf(key)
	_, existed := t.items[key]
	cp := make([]byte, len(val))
	copy(cp, val)
	t.items[key] = cp

	h := sha256.New()
	h.Write([]byte("xyz-trie-leaf|"))
	h.Write([]byte(key))
	h.Write([]byte{0})
	h.Write(cp)
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	t.digests[key] = sum

	if !existed {
		t.buckets[b] = append(t.buckets[b], key)
	}
	t.dirty[b] = true
	t.anyDirt = true
}

// Commit recomputes ONLY dirty leaf buckets and their O(1) ancestor hashes up to Root.
func (t *FastMerkleTrie) Commit() [32]byte {
	if !t.anyDirt {
		return t.root
	}
	var l2Dirty [256]bool
	var l1Dirty [16]bool

	for b := 0; b < 4096; b++ {
		if !t.dirty[b] {
			continue
		}
		sort.Strings(t.buckets[b])
		h := sha256.New()
		h.Write([]byte("L3|"))
		for _, k := range t.buckets[b] {
			d := t.digests[k]
			h.Write(d[:])
		}
		copy(t.l3Hash[b][:], h.Sum(nil))
		t.dirty[b] = false
		l2Dirty[b>>4] = true
		l1Dirty[b>>8] = true
	}
	for i := 0; i < 256; i++ {
		if !l2Dirty[i] {
			continue
		}
		h := sha256.New()
		h.Write([]byte("L2|"))
		for c := 0; c < 16; c++ {
			h.Write(t.l3Hash[(i<<4)|c][:])
		}
		copy(t.l2Hash[i][:], h.Sum(nil))
	}
	for i := 0; i < 16; i++ {
		if !l1Dirty[i] {
			continue
		}
		h := sha256.New()
		h.Write([]byte("L1|"))
		for c := 0; c < 16; c++ {
			h.Write(t.l2Hash[(i<<4)|c][:])
		}
		copy(t.l1Hash[i][:], h.Sum(nil))
	}
	hr := sha256.New()
	hr.Write([]byte("ROOT|"))
	for i := 0; i < 16; i++ {
		hr.Write(t.l1Hash[i][:])
	}
	copy(t.root[:], hr.Sum(nil))
	t.anyDirt = false
	return t.root
}

func (t *FastMerkleTrie) RootHash() [32]byte {
	return t.Commit()
}

// DeltaSyncStats measures exact wire bytes exchanged vs naive full-state sync.
type DeltaSyncStats struct {
	AlreadyIdentical bool    `json:"already_identical"`
	HashProbesSent   int     `json:"hash_probes_sent"`
	DeltaKeysSent    int     `json:"delta_keys_sent"`
	DeltaWireBytes   int     `json:"delta_wire_bytes"`
	NaiveFullBytes   int     `json:"naive_full_bytes"`
	BandwidthSavingX float64 `json:"bandwidth_saving_x"`
	Converged        bool    `json:"converged"`
}

// ReconcileBidirectional synchronizes two decentralized nodes (A <-> B) by descending ONLY
// divergent Merkle branches (Root -> L1 -> L2 -> L3) and transferring ONLY missing/differing keys.
func ReconcileBidirectional(a, b *FastMerkleTrie) DeltaSyncStats {
	ra := a.Commit()
	rb := b.Commit()

	naiveBytes := 0
	for k, v := range a.items {
		naiveBytes += len(k) + len(v)
	}
	for k, v := range b.items {
		naiveBytes += len(k) + len(v)
	}

	// Root match = 0 delta bytes transferred!
	if ra == rb {
		return DeltaSyncStats{
			AlreadyIdentical: true,
			HashProbesSent:   1,
			DeltaWireBytes:   32,
			NaiveFullBytes:   naiveBytes,
			BandwidthSavingX: float64(maxInt(1, naiveBytes)) / 32.0,
			Converged:        true,
		}
	}

	probes := 1 // root
	wireBytes := 32
	deltaKeys := 0

	// Level 1 (16 branches)
	probes += 16
	wireBytes += 16 * 32
	for i := 0; i < 16; i++ {
		if a.l1Hash[i] == b.l1Hash[i] {
			continue
		}
		// Level 2 (16 children of divergent L1)
		probes += 16
		wireBytes += 16 * 32
		for j := 0; j < 16; j++ {
			l2 := (i << 4) | j
			if a.l2Hash[l2] == b.l2Hash[l2] {
				continue
			}
			// Level 3 (16 leaf buckets of divergent L2)
			probes += 16
			wireBytes += 16 * 32
			for c := 0; c < 16; c++ {
				l3 := (l2 << 4) | c
				if a.l3Hash[l3] == b.l3Hash[l3] {
					continue
				}
				// Reconcile only this tiny leaf bucket!
				for _, k := range a.buckets[l3] {
					if bd, ok := b.digests[k]; !ok || bd != a.digests[k] {
						val := a.items[k]
						b.Put(k, val)
						deltaKeys++
						wireBytes += len(k) + len(val)
					}
				}
				for _, k := range b.buckets[l3] {
					if ad, ok := a.digests[k]; !ok || ad != b.digests[k] {
						val := b.items[k]
						a.Put(k, val)
						deltaKeys++
						wireBytes += len(k) + len(val)
					}
				}
			}
		}
	}

	converged := a.Commit() == b.Commit()
	return DeltaSyncStats{
		AlreadyIdentical: false,
		HashProbesSent:   probes,
		DeltaKeysSent:    deltaKeys,
		DeltaWireBytes:   wireBytes,
		NaiveFullBytes:   naiveBytes,
		BandwidthSavingX: round4(float64(maxInt(1, naiveBytes)) / float64(maxInt(1, wireBytes))),
		Converged:        converged,
	}
}
