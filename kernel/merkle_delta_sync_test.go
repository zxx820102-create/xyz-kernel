package kernel

import (
	"fmt"
	"testing"
	"time"
)

func TestDecentralizedMerkleDeltaSync100KRecords(t *testing.T) {
	nodeA := NewFastMerkleTrie()
	nodeB := NewFastMerkleTrie()

	// Seed 100,000 identical memories on BOTH Earth-node A and Mars-node B
	const nCommon = 100000
	payload := []byte("verified-memory-payload-64-bytes-long-for-realistic-wire-sizing!")
	for i := 0; i < nCommon; i++ {
		k := fmt.Sprintf("cosmic_mem_%06d", i)
		nodeA.Put(k, payload)
		nodeB.Put(k, payload)
	}
	// Introduce 2 divergent new memories on Node A and 1 on Node B (3 total deltas out of 100,003!)
	nodeA.Put("delta_from_earth_1", payload)
	nodeA.Put("delta_from_earth_2", payload)
	nodeB.Put("delta_from_mars_1", payload)

	nodeA.Commit()
	nodeB.Commit()
	if nodeA.RootHash() == nodeB.RootHash() {
		t.Fatalf("expected divergent roots before sync")
	}

	// Run bidirectional O(log N) Merkle Delta Reconciliation
	t0 := time.Now()
	stats := ReconcileBidirectional(nodeA, nodeB)
	dur := time.Since(t0)

	if !stats.Converged {
		t.Fatalf("CRITICAL: nodes failed to converge after Merkle Delta Sync!")
	}
	if stats.DeltaKeysSent != 3 {
		t.Fatalf("expected exactly 3 delta keys transferred, got %d", stats.DeltaKeysSent)
	}
	if stats.BandwidthSavingX < 1000.0 {
		t.Fatalf("expected >1000x bandwidth reduction, got %.1fx", stats.BandwidthSavingX)
	}

	// Second sync round must detect RootHash match immediately (0 delta keys, 32 bytes!)
	stats2 := ReconcileBidirectional(nodeA, nodeB)
	if !stats2.AlreadyIdentical || stats2.DeltaKeysSent != 0 {
		t.Fatalf("expected idempotent 0-delta second sync, got %+v", stats2)
	}

	t.Logf("MERKLE DELTA SYNC (100K records, 3 deltas): dur=%v | delta_keys=%d | wire=%dB vs naive=%dB (BANDWIDTH SAVING=%.1fx) | 2nd_round_wire=%dB (%.0fx)",
		dur, stats.DeltaKeysSent, stats.DeltaWireBytes, stats.NaiveFullBytes, stats.BandwidthSavingX,
		stats2.DeltaWireBytes, stats2.BandwidthSavingX)
}
