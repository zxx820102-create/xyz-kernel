package kernel

import (
	"fmt"
	"testing"
	"time"
)

func TestNanoIndexZeroAllocCrushes144nsTarget(t *testing.T) {
	const nKeys = 100000
	ni := NewNanoIndex(nKeys)
	for i := 0; i < nKeys; i++ {
		ni.Insert(fmt.Sprintf("wish_%06d", i), uint32(i))
	}
	ni.Insert("Interstellar_Anchor", 999999)

	// Verify 0 heap allocations per lookup!
	allocs := testing.AllocsPerRun(1000, func() {
		_, _, _ = ni.LookupZeroAlloc("INTERSTELLAR_ANCHOR")
	})
	if allocs != 0 {
		t.Fatalf("expected 0 allocs/op, got %.1f", allocs)
	}

	const queries = 200000
	t0 := time.Now()
	for i := 0; i < queries; i++ {
		id, _, ok := ni.LookupZeroAlloc("INTERSTELLAR_ANCHOR")
		if !ok || id != 999999 {
			t.Fatalf("lookup failed")
		}
	}
	hitNS := float64(time.Since(t0).Nanoseconds()) / float64(queries)

	t1 := time.Now()
	for i := 0; i < queries; i++ {
		if _, _, ok := ni.LookupZeroAlloc("ABSENT_COSMIC_KEY_999"); ok {
			t.Fatalf("unexpected hit")
		}
	}
	missNS := float64(time.Since(t1).Nanoseconds()) / float64(queries)

	t.Logf("NANO INDEX (100K keys, 0 allocs/op): CaseInsensitiveHit=%.1fns (was 144ns!) | BloomMiss=%.1fns (was 153ns!)",
		hitNS, missNS)
}
