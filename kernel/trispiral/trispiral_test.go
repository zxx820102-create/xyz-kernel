package trispiral

import "testing"

func TestTriSpiralStandaloneSubpackageFullLifecycle(t *testing.T) {
	r := NewRouter()

	if _, err := r.PublishSmall(WisdomCapsule{Domain: "memory"}); err == nil {
		t.Fatalf("expected error on incomplete capsule")
	}
	if _, err := r.PublishSmall(WisdomCapsule{Domain: "m", AuthorID: "a", Problem: "p", Method: "m"}); err == nil {
		t.Fatalf("expected error on missing falsifier")
	}
	if _, err := r.PublishSmall(WisdomCapsule{Domain: "m", AuthorID: "a", Problem: "p @" + "gmail.com", Method: "m", Counterexample: "c"}); err == nil {
		t.Fatalf("expected error on email leak")
	}
	if _, err := r.PromoteToMedium("missing", "bob", true); err == nil {
		t.Fatalf("expected error on missing small capsule")
	}
	if _, err := r.PromoteToLarge("missing", "carol", 5, true); err == nil {
		t.Fatalf("expected error on missing medium capsule")
	}
	if _, err := r.AbsorbIntoSmall("missing"); err == nil {
		t.Fatalf("expected error on missing upstream wisdom")
	}

	c, err := r.PublishSmall(WisdomCapsule{
		Domain: "memory", AuthorID: "alice",
		Problem: "keyword miss", Method: "bilingual fuzzy recall", Counterexample: "chinese query recalls english note",
	})
	if err != nil {
		t.Fatalf("PublishSmall: %v", err)
	}
	if _, err := r.PromoteToMedium(c.ID, "alice", true); err == nil {
		t.Fatalf("self-promotion must fail")
	}
	if _, err := r.PromoteToMedium(c.ID, "bob", false); err == nil {
		t.Fatalf("failed counterexample must fail")
	}
	if _, err := r.PromoteToMedium(c.ID, "bob", true); err != nil {
		t.Fatalf("PromoteToMedium: %v", err)
	}
	if _, err := r.PromoteToLarge(c.ID, "alice", 5, true); err == nil {
		t.Fatalf("author self-promotion to large must fail")
	}
	if _, err := r.PromoteToLarge(c.ID, "carol", 0, true); err == nil {
		t.Fatalf("zero gain must fail")
	}
	if _, err := r.PromoteToLarge(c.ID, "carol", 5, false); err == nil {
		t.Fatalf("red CI must fail")
	}
	l, err := r.PromoteToLarge(c.ID, "carol", 8.5, true)
	if err != nil || l.Tier != TierLargeXYZ {
		t.Fatalf("PromoteToLarge: %+v %v", l, err)
	}
	// Absorb into a fresh personal node.
	r2 := NewRouter()
	r2.medium[c.ID] = c
	if _, err := r2.AbsorbIntoSmall(c.ID); err != nil {
		t.Fatalf("AbsorbIntoSmall from medium: %v", err)
	}
	s, m, lg, fails := r.Counts()
	if s != 1 || m != 1 || lg != 1 || fails != 3 {
		t.Fatalf("unexpected counts (%d,%d,%d,%d)", s, m, lg, fails)
	}
}
