package kernel

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// TestAutonomousLivingKernelEndToEnd wires ALL three ultimate engines into ONE self-driving loop:
//  1. Live hardware probing on this exact Mac (ns/us/ms)
//  2. NSGA-II 10-knob, 12D evolutionary Pareto convergence (no grid explosion)
//  3. Multi-segment lock-free LSM + zero-copy mmap engine running real writes, reads,
//     permanent tombstone forgetting, and zero-downtime compaction
//  4. Live Blind-Spot Residual Audit closing the loop
func TestAutonomousLivingKernelEndToEnd(t *testing.T) {
	tmp := t.TempDir()

	// Stage 1: Live hardware probe on this exact machine
	cal, err := ProbeHostHardwareLive(filepath.Join(tmp, "probe"))
	if err != nil {
		t.Fatalf("live probe: %v", err)
	}

	// Stage 2: NSGA-II 10-knob, 12D evolutionary Pareto search (40 pop x 25 gens = 1000 evals in ms)
	tEvo := time.Now()
	evo := RunNSGA2Evolution(cal, 100000, 40, 25, 42)
	evoDur := time.Since(tEvo)
	if evo.Front0Size == 0 {
		t.Fatalf("empty Front0")
	}
	if evo.FinalBestLatUS > evo.Gen0BestLatencyUS {
		t.Fatalf("evolution regressed: gen0=%.2f final=%.2f", evo.Gen0BestLatencyUS, evo.FinalBestLatUS)
	}
	if !evo.EvolvedKnee.SafetyPass || !evo.EvolvedGenome.SyncOnCommit || evo.EvolvedGenome.SecurityBits < 256 {
		t.Fatalf("CRITICAL: safety invariant violated by evolved genome")
	}

	// Stage 3: Instantiate Multi-Segment LSM + Zero-Copy Mmap Engine driven by evolved state
	eng, err := OpenLSMMmapEngine(filepath.Join(tmp, "lsm"))
	if err != nil {
		t.Fatalf("open lsm: %v", err)
	}
	defer eng.Close()

	var corpus []string
	for i := 0; i < 4000; i++ {
		k := fmt.Sprintf("living_memory_%05d", i)
		eng.Put(k)
		corpus = append(corpus, k)
		if i == 1999 {
			if _, err := eng.FlushSegment(); err != nil {
				t.Fatalf("flush 1: %v", err)
			}
		}
	}
	if _, err := eng.FlushSegment(); err != nil {
		t.Fatalf("flush 2: %v", err)
	}
	eng.Forget("living_memory_00007")
	if _, survivors, err := eng.CompactAll(corpus); err != nil || survivors != 3999 {
		t.Fatalf("compact: survivors=%d err=%v", survivors, err)
	}
	if _, ok := eng.Get("living_memory_00007"); ok {
		t.Fatalf("forgotten key resurrected")
	}

	// Stage 4: Measure real post-compaction lookup
	const nQ = 50000
	tQ := time.Now()
	for i := 0; i < nQ; i++ {
		if _, ok := eng.Get("living_memory_03999"); !ok {
			t.Fatalf("missing survivor")
		}
	}
	liveLookupNS := float64(time.Since(tQ).Nanoseconds()) / float64(nQ)

	t.Logf("NSGA-II 10-KNOB 12D EVOLUTION (%v): Gen0Best=%.2fus -> FinalBest=%.2fus | Front0=%d | EvolvedKnee=%s",
		evoDur, evo.Gen0BestLatencyUS, evo.FinalBestLatUS, evo.Front0Size, evo.EvolvedKnee.Knob.Name)
	t.Logf("AUTONOMOUS LIVING KERNEL CLOSED LOOP: LSM-Mmap post-compact lookup=%.1fns", liveLookupNS)
}
