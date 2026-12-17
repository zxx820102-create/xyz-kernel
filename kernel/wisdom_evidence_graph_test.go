package kernel

import "testing"

func TestWisdomEvidenceGraphReplicationAndCascadingFalsification(t *testing.T) {
	g := NewWisdomEvidenceGraph()

	// Unfalsifiable dogma MUST be rejected!
	if _, err := g.AddClaim("cosmic", "unfalsifiable claim", "", nil); err == nil {
		t.Fatalf("CRITICAL: unfalsifiable claim was accepted!")
	}

	// Build a 3-layer knowledge chain: Base Axiom -> Derived Method -> Applied Healing Protocol
	c1, err := g.AddClaim("human", "Slow 6-bpm golden-ratio breathing lowers HRV stress", "RCT shows no HRV improvement vs control", nil)
	if err != nil {
		t.Fatalf("add c1: %v", err)
	}
	c2, err := g.AddClaim("human", "16.18s visual light pacing entrains 6-bpm breathing", "Eye-tracking + respiratory belt shows no entrainment", []string{c1.ID})
	if err != nil {
		t.Fatalf("add c2: %v", err)
	}
	c3, err := g.AddClaim("society", "Daily 16.18s web portal reduces user anxiety", "Longitudinal study shows zero delta", []string{c2.ID})
	if err != nil {
		t.Fatalf("add c3: %v", err)
	}

	// Independent replications strengthen confidence toward Verified
	_, _ = g.recordReporter(c1.ID, "lab-1")
	v1, err := g.recordReporter(c1.ID, "lab-2")
	if err != nil || v1.Status != ClaimVerified || v1.Confidence <= 0.8 {
		t.Fatalf("expected verified c1, got %+v err=%v", v1, err)
	}

	// Now suppose a new counterexample falsifies c2 -> c3 MUST automatically flip to ClaimNeedsAudit!
	flagged, err := g.FalsifyWithCounterexample(c2.ID, "2027 multi-center trial showed visual pacing failed without audio cue")
	if err != nil || flagged != 1 {
		t.Fatalf("expected 1 downstream claim flagged, got %d err=%v", flagged, err)
	}
	gotC2, _ := g.Get(c2.ID)
	gotC3, _ := g.Get(c3.ID)
	if gotC2.Status != ClaimFalsified || gotC3.Status != ClaimNeedsAudit {
		t.Fatalf("truth maintenance cascade failed: c2=%s c3=%s", gotC2.Status, gotC3.Status)
	}

	t.Logf("WISDOM EVIDENCE GRAPH PASS: c1=%s(conf=%.2f) | falsified c2 -> auto-flagged %d downstream claim(s) (%s) for reverification!",
		v1.Status, v1.Confidence, flagged, gotC3.Status)
}

// 自 wisdom_evidence_graph.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
func (g *WisdomEvidenceGraph) Get(claimID string) (WisdomClaim, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	c, ok := g.claims[claimID]
	if !ok {
		return WisdomClaim{}, false
	}
	return *c, true
}
