package kernel

import "testing"

func TestWishCommonsVoluntaryMatchingAndWisherSovereignty(t *testing.T) {
	cm := NewWishCommons()

	// 1. Human posts a wish; two volunteers offer matching capability
	w, err := cm.PostWish("human-alice", "healing/sleep", "Need gentle 6-bpm breathing guidance tonight", true)
	if err != nil {
		t.Fatalf("post wish: %v", err)
	}
	_, _ = cm.RegisterOffer("volunteer-bob", "healing/sleep", 10)
	_, _ = cm.RegisterOffer("volunteer-carol", "edu/math", 5)

	matches, err := cm.MatchHelpers(w.ID)
	if err != nil || len(matches) != 1 || matches[0].HelperID != "volunteer-bob" {
		t.Fatalf("expected 1 match (volunteer-bob), got %+v err=%v", matches, err)
	}

	// 2. Helper CANNOT self-claim fulfillment!
	if _, err := cm.ConfirmFulfilled(w.ID, "volunteer-bob", "volunteer-bob"); err == nil {
		t.Fatalf("CRITICAL: helper self-claimed wish fulfillment!")
	}

	// 3. Only the original wish-maker confirms real fulfillment
	done, err := cm.ConfirmFulfilled(w.ID, "human-alice", "volunteer-bob")
	if err != nil || !done.Fulfilled || done.HelperID != "volunteer-bob" {
		t.Fatalf("wisher confirmation failed: %+v err=%v", done, err)
	}
	t.Logf("WISH COMMONS (MODULE #6) PASS: wish=%s matched %d voluntary helper -> confirmed ONLY by wish-maker (helper self-claim=BLOCKED)", w.ID, len(matches))
}
