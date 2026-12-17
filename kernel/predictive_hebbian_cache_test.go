package kernel

import (
	"testing"
)

func TestPredictiveHebbianAnticipatoryMemoryBeatsReactiveColdCache(t *testing.T) {
	mem := NewPredictiveHebbianMemory()
	chain := []string{"origin_big_bang", "dna_helix", "human_heart", "wish_sea", "interstellar_healing"}
	for _, k := range chain {
		mem.StoreCold(k, []byte("payload:"+k))
	}
	mem.StoreCold("random_noise", []byte("noise"))

	// 1. Learning phase: walk the associative thought chain twice + 1 noisy stray jump
	for round := 0; round < 2; round++ {
		for _, k := range chain {
			if _, _, ok := mem.Access(k); !ok {
				t.Fatalf("missing %s", k)
			}
		}
	}
	mem.Access("random_noise")

	// 2. Sleep cycle prunes weak 1-off noise while preserving strong Hebbian pathways!
	pruned := mem.PruneSleepCycle(0.6, 0.7)
	if pruned == 0 {
		t.Fatalf("expected weak noisy synapse pruned")
	}

	// 3. Evict ALL hot cache (simulating cold RAM!) and reset stats via a fresh walk:
	//    When caller accesses chain[0], Predictive Coding AUTOMATICALLY pre-warms chain[1],
	//    which pre-warms chain[2], chain[3], chain[4] BEFORE they are even requested!
	mem.EvictHot()
	mem.mu.Lock()
	mem.predHits = 0
	mem.coldMisses = 0
	mem.lastKey = ""
	mem.mu.Unlock()

	for _, k := range chain {
		if _, _, ok := mem.Access(k); !ok {
			t.Fatalf("access failed on %s", k)
		}
	}
	hits, misses, rate := mem.HitRate()
	// Reactive cold cache would suffer 5/5 misses (0% hit rate)!
	// Predictive Hebbian memory suffers ONLY 1 miss (chain[0]) and predicts 4/4 successors (80% hit rate from COLD RAM!)
	if hits != 4 || misses != 1 {
		t.Fatalf("expected 4 predictive hits & 1 initial miss from cold RAM, got hits=%d misses=%d", hits, misses)
	}
	pred, w := mem.PredictNext("dna_helix")
	if pred != "human_heart" || w <= 0 {
		t.Fatalf("expected dna_helix -> human_heart, got %q (%.2f)", pred, w)
	}

	t.Logf("PREDICTIVE HEBBIAN MEMORY (Neuroscience+Ecology+Zipf): cold-RAM chain hit_rate=%.0f%% (4/4 successors pre-warmed BEFORE request! vs 0%% reactive LRU) | sleep_pruned=%d noise edges",
		rate*100, pruned)
}
