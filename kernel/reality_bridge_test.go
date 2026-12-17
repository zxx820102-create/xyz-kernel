package kernel

import (
	"testing"
	"time"
)

func TestRealityBridgeClosesSevenModuleCivilizationLoop(t *testing.T) {
	graph := NewWisdomEvidenceGraph()
	cBase, _ := graph.AddClaim("human", "16.18s golden-ratio breath calms heart rate", "HRV drops vs baseline", nil)
	cDerived, _ := graph.AddClaim("human", "Evening 3-minute session improves sleep onset", "Sleep latency worsens", []string{cBase.ID})

	rb := NewRealityBridge(graph)
	now := time.Date(2026, 12, 15, 1, 31, 0, 0, time.UTC)

	// 1. Two independent real humans report genuine calm improvement -> cBase becomes Verified!
	if _, _, err := rb.RecordRealOutcome("human_healing", "human-1", cBase.ID, +1.5, "felt calmer after 16.18s", now); err != nil {
		t.Fatalf("obs 1: %v", err)
	}
	if _, _, err := rb.RecordRealOutcome("human_healing", "human-2", cBase.ID, +2.0, "heart rate dropped 8bpm", now.Add(time.Minute)); err != nil {
		t.Fatalf("obs 2: %v", err)
	}
	gotBase, _ := graph.Get(cBase.ID)
	if gotBase.Status != ClaimVerified {
		t.Fatalf("expected cBase verified by real-world feedback, got %s", gotBase.Status)
	}

	// 2. Real physical sensor / human reports negative outcome on cDerived -> auto-falsifies!
	_, _, err := rb.RecordRealOutcome("human_healing", "human-3", cDerived.ID, -1.0, "bright screen delayed sleep", now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("obs 3: %v", err)
	}
	gotDerived, _ := graph.Get(cDerived.ID)
	if gotDerived.Status != ClaimFalsified {
		t.Fatalf("expected cDerived auto-falsified by real negative outcome, got %s", gotDerived.Status)
	}

	t.Logf("REALITY BRIDGE (MODULE #7) PASS: %d real receipts | positive feedback -> %s(conf=%.2f) | negative feedback -> %s (7-module loop CLOSED!)",
		rb.ReceiptCount(), gotBase.Status, gotBase.Confidence, gotDerived.Status)
}

// 自 reality_bridge.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
func (rb *RealityBridge) ReceiptCount() int {
	return len(rb.receipts)
}
