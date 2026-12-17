package kernel

import (
	"sync"
	"testing"
	"time"
)

func TestBridgeCountsDistinctReportersOnce(t *testing.T) {
	g := NewWisdomEvidenceGraph()
	c, _ := g.AddClaim("systems", "faster", "latency increase", nil)
	rb := NewRealityBridge(g)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := rb.RecordRealOutcome("host_hardware", "one", c.ID, 1, "same", time.Unix(0, 1)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	other := NewRealityBridge(g)
	if _, _, err := other.RecordRealOutcome("host_hardware", "one", c.ID, 1, "repeat", time.Unix(0, 2)); err != nil {
		t.Fatal(err)
	}
	got, _ := g.Get(c.ID)
	if got.Replications != 1 || got.Status != ClaimHypothesis || rb.ReceiptCount() != 1 {
		t.Fatalf("%+v receipts=%d", got, rb.ReceiptCount())
	}
	if _, _, err := other.RecordRealOutcome("host_hardware", "two", c.ID, 1, "other", time.Unix(0, 3)); err != nil {
		t.Fatal(err)
	}
	got, _ = g.Get(c.ID)
	if got.Replications != 2 {
		t.Fatal(got)
	}
}
func TestBlockedDependencyCannotBeRevivedByVote(t *testing.T) {
	g := NewWisdomEvidenceGraph()
	a, _ := g.AddClaim("a", "a", "x", nil)
	b, _ := g.AddClaim("b", "b", "y", []string{a.ID})
	g.recordReporter(b.ID, "lab-1")
	g.recordReporter(b.ID, "lab-2")
	g.FalsifyWithCounterexample(a.ID, "x")
	if n, err := g.FalsifyWithCounterexample(a.ID, "x"); err != nil || n != 0 {
		t.Fatal("repeated rejection cascaded again")
	}
	for _, dep := range []string{a.ID, b.ID} {
		if _, err := g.AddClaim("c", "c", "z", []string{dep}); err == nil {
			t.Fatal("invalid parent accepted")
		}
	}
	if _, err := g.recordReporter(b.ID, "lab-3"); err == nil {
		t.Fatal("upstream invalid")
	}
	if got, _ := g.Get(b.ID); got.Status != ClaimNeedsAudit {
		t.Fatal(got)
	}
}
