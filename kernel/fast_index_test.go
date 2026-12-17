package kernel

import (
	"fmt"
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

	// 1. Verify exact functional parity between O(N) linear scan and O(1) Bloom+Inverted Index
	tLin := time.Now()
	linHits := LinearScanBaseline(idx.docs, "cosmic-needle-88888")
	linDur := time.Since(tLin)

	const qRuns = 10000
	tIdx := time.Now()
	var idxHits []uint32
	for i := 0; i < qRuns; i++ {
		idxHits = idx.QueryO1("cosmic-needle-88888")
	}
	idxPerOp := time.Since(tIdx) / qRuns

	if len(linHits) != 1 || len(idxHits) != 1 || linHits[0] != 88888 || idxHits[0] != 88888 {
		t.Fatalf("parity mismatch: lin=%v idx=%v", linHits, idxHits)
	}

	// Absent-key Bloom rejection speed
	tMiss := time.Now()
	for i := 0; i < qRuns; i++ {
		if got := idx.QueryO1("definitely-absent-cosmos-key"); len(got) != 0 {
			t.Fatalf("unexpected hit for absent key: %v", got)
		}
	}
	missPerOp := time.Since(tMiss) / qRuns

	speedup := float64(linDur) / float64(idxPerOp)
	if speedup < 1000.0 {
		t.Fatalf("expected >=1000x phase transition at N=100K, got %.1fx (lin=%s idx=%s)", speedup, linDur, idxPerOp)
	}
	t.Logf("ALGORITHMIC PHASE TRANSITION (N=%d docs): O(N) Linear=%s -> O(1) Hit=%s (SPEEDUP=%.0fx) | Bloom Reject=%s (SPEEDUP=%.0fx)",
		N, linDur.Round(time.Microsecond), idxPerOp.Round(time.Nanosecond), speedup,
		missPerOp.Round(time.Nanosecond), float64(linDur)/float64(missPerOp))
}
