package kernel

import (
	"math"
	"testing"
)

func TestCareBountyEscrowMultiWinnerSplitAndAntiGhostingTimeSafety(t *testing.T) {
	book := NewCareBountyBook()
	book.Credit("alice", 100.0)

	// 1. Escrow lock: insufficient credits rejected; valid 60-credit bounty locks cleanly
	if _, err := book.PostBounty("alice", "too-big", 150.0, 1000, 2000, 300); err == nil {
		t.Fatalf("expected ERR_BOUNTY_INSUFFICIENT_CREDITS")
	}
	bt, err := book.PostBounty("alice", "Build accessible bilingual healing guide", 60.0, 1000, 2000, 300)
	if err != nil || book.Balances["alice"] != 40.0 {
		t.Fatalf("PostBounty escrow lock failed: err=%v bal=%.2f", err, book.Balances["alice"])
	}

	// 2. Multiple helpers collaborate on the SAME bounty; self-submission blocked!
	if err := book.SubmitWork(bt.ID, "alice", "self", 1100); err == nil {
		t.Fatalf("expected ERR_BOUNTY_INVALID_HELPER_OR_SELF")
	}
	_ = book.SubmitWork(bt.ID, "bob", "Core writing & medical review", 1200)
	_ = book.SubmitWork(bt.ID, "carol", "Warm visual layout", 1300)
	_ = book.SubmitWork(bt.ID, "dave", "Bilingual translation", 1400)

	// Non-sponsor cannot award!
	if _, err := book.AwardSplit(bt.ID, "bob", map[string]float64{"bob": 1}); err == nil {
		t.Fatalf("expected ERR_ONLY_SPONSOR_MAY_AWARD")
	}
	// Multi-winner collaborative split: 60% Bob + 25% Carol + 15% Dave = 36 + 15 + 9 = 60!
	payouts, err := book.AwardSplit(bt.ID, "alice", map[string]float64{"bob": 60, "carol": 25, "dave": 15})
	if err != nil {
		t.Fatalf("AwardSplit failed: %v", err)
	}
	if math.Abs(payouts["bob"]-36.0) > 1e-4 || math.Abs(payouts["carol"]-15.0) > 1e-4 || math.Abs(payouts["dave"]-9.0) > 1e-4 {
		t.Fatalf("unexpected multi-winner split: %+v", payouts)
	}

	// 3. Time-safety: (a) Expired with 0 submissions -> 100% refund to sponsor
	btEmpty, _ := book.PostBounty("alice", "Unclaimed task", 20.0, 1000, 1500, 100)
	if _, err := book.ResolveExpired(btEmpty.ID, 1550); err == nil {
		t.Fatalf("expected ERR_BOUNTY_NOT_YET_EXPIRED during grace period")
	}
	stEmpty, err := book.ResolveExpired(btEmpty.ID, 1601)
	if err != nil || stEmpty != "refunded" || book.Balances["alice"] != 40.0 {
		t.Fatalf("expected clean 100%% refund: st=%q bal=%.2f err=%v", stEmpty, book.Balances["alice"], err)
	}

	// 4. Time-safety: (b) Sponsor ghosts after 2 helpers submitted -> automatic fair anti-ghost split!
	btGhost, _ := book.PostBounty("alice", "Ghosted task", 20.0, 1000, 1500, 100)
	_ = book.SubmitWork(btGhost.ID, "eve", "work-1", 1200)
	_ = book.SubmitWork(btGhost.ID, "frank", "work-2", 1300)
	stGhost, err := book.ResolveExpired(btGhost.ID, 1601)
	if err != nil || stGhost != "settled_anti_ghost" || book.Balances["eve"] != 10.0 || book.Balances["frank"] != 10.0 {
		t.Fatalf("anti-ghost settlement failed: st=%q eve=%.2f frank=%.2f err=%v", stGhost, book.Balances["eve"], book.Balances["frank"], err)
	}

	t.Logf("CARE BOUNTY ESCROW: MultiWinnerSplit(Bob=36 Carol=15 Dave=9) | ExpiredRefund=100%% | AntiGhostSplit(Eve=10 Frank=10)")
}
