package kernel

import "testing"

func TestTriSpiralEvolutionGatesPrivacyAndFailedLessons(t *testing.T) {
	r := NewTriSpiralRouter()

	// 1. Privacy leak & missing falsifier must fail closed.
	if _, err := r.PublishSmall(WisdomCapsule{
		Domain: "memory", AuthorID: "alice", Problem: "p", Method: "m",
	}); err == nil {
		t.Fatalf("expected error for missing counterexample")
	}
	if _, err := r.PublishSmall(WisdomCapsule{
		Domain: "memory", AuthorID: "alice", Problem: "read /" + "Users" + "/secret", Method: "m", Counterexample: "c",
	}); err == nil {
		t.Fatalf("expected error for private path leak")
	}

	// 2. Valid Small XYZ experiment -> non-author Medium promotion -> Large promotion.
	c, err := r.PublishSmall(WisdomCapsule{
		Domain: "storage", AuthorID: "alice",
		Problem:        "single volume hits 20k cap",
		Method:         "auto-shard into sequential vol-NNNN.xyze with cross-volume search",
		Counterexample: "TestMultiVolumeAutoShardDedupSearchAndExcerpt fails on single vault",
	})
	if err != nil {
		t.Fatalf("PublishSmall: %v", err)
	}
	if _, err := r.PromoteToMedium(c.ID, "alice", true); err == nil {
		t.Fatalf("author must not self-promote to Medium XYZ")
	}
	if _, err := r.PromoteToMedium(c.ID, "bob", false); err == nil {
		t.Fatalf("failed counterexample must be rejected and recorded as FailedLesson")
	}
	if _, err := r.PromoteToMedium(c.ID, "bob", true); err != nil {
		t.Fatalf("PromoteToMedium: %v", err)
	}

	// 3. Large promotion rejects zero A/B gain (and records lesson), accepts real gain + cross-OS green.
	if _, err := r.PromoteToLarge(c.ID, "carol", 0, true); err == nil {
		t.Fatalf("zero A/B gain must not promote to Large XYZ")
	}
	if _, err := r.PromoteToLarge(c.ID, "carol", 12.5, false); err == nil {
		t.Fatalf("red cross-OS CI must not promote to Large XYZ")
	}
	large, err := r.PromoteToLarge(c.ID, "carol", 12.5, true)
	if err != nil || large.Tier != TierLargeXYZ {
		t.Fatalf("PromoteToLarge: %+v %v", large, err)
	}

	// 4. Downward absorption into a fresh personal node works peacefully.
	if got, err := r.AbsorbIntoSmall(large.ID); err != nil || got.ID != large.ID {
		t.Fatalf("AbsorbIntoSmall: %+v %v", got, err)
	}
	s, m, l, fails := r.Counts()
	if s != 1 || m != 1 || l != 1 || fails != 3 {
		t.Fatalf("unexpected counts (s=%d m=%d l=%d fails=%d), want (1,1,1,3)", s, m, l, fails)
	}
}
