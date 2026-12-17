package kernel

import (
	"fmt"
	"sort"
	"testing"
	"time"
)

func TestBloomInvertedIndexTenThousandXPhaseTransition(t *testing.T) {
	const N = 100000
	idx := NewFastInvertedIndex(N)
	for i := 0; i < N; i++ {
		if i == 88888 {
			idx.AddDoc("cosmic-needle-88888 golden-ratio healing-star")
		} else {
			idx.AddDoc(fmt.Sprintf("memory-record-%d routine-telemetry-entry", i))
		}
	}

	// One scheduling pause on the scan or the query batch distorted the old
	// single observation. Retain the same dataset, hit, miss and 1000x bar.
	const query = "cosmic-needle-88888"
	timeBatch := func(label string, begin int, f func() []uint32, want bool) float64 {
		t.Helper()
		for n := begin; n <= begin*128; n *= 2 {
			start := time.Now()
			for i := 0; i < n; i++ {
				hits := f()
				if (want && (len(hits) != 1 || hits[0] != 88888)) || (!want && len(hits) != 0) {
					t.Fatalf("%s parity mismatch: %v", label, hits)
				}
			}
			elapsed := time.Since(start)
			if elapsed >= 20*time.Millisecond {
				return float64(elapsed.Nanoseconds()) / float64(n)
			}
		}
		t.Fatalf("%s timer unavailable", label)
		return 0
	}
	scan := func() float64 {
		return timeBatch("scan", 1, func() []uint32 { return LinearScanBaseline(idx.docs, query) }, true)
	}
	hit := func() float64 { return timeBatch("hit", 10000, func() []uint32 { return idx.QueryO1(query) }, true) }
	var ratios [6]float64
	for i := range ratios {
		var linear, indexed float64
		if i%2 == 0 {
			linear = scan()
			indexed = hit()
		} else {
			indexed = hit()
			linear = scan()
		}
		ratios[i] = linear / indexed
		t.Logf("pair=%d scan_first=%t linear_ns=%.2f hit_ns=%.2f ratio=%.2f", i+1, i%2 == 0, linear, indexed, ratios[i])
	}
	miss := timeBatch("miss", 10000, func() []uint32 { return idx.QueryO1("definitely-absent-cosmos-key") }, false)
	sort.Float64s(ratios[:])
	median := (ratios[2] + ratios[3]) / 2
	t.Logf("N=%d median speedup=%.1fx miss_ns=%.2f", N, median, miss)
	if median < 1000.0 {
		t.Fatalf("expected median >=1000x at N=100K, got %.1fx", median)
	}
}
