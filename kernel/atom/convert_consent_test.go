package atom

import (
	"testing"
	"time"
)

// REVIEW-ATOM1-1 (claude-drain rev1): a tier or a failure is not consent; converters must leave Consent nil.
func TestConvertersDoNotFabricateConsent(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	fl := FromFailedLesson(SpiralFailure{CapsuleID: "cap9", Domain: "healing", Reason: "alice 的私事"})
	if fl.Consent != nil || fl.VisibleTo("eve", now) || fl.Validate() != nil {
		t.Errorf("failed lesson fabricated consent=%+v visible_to_eve=%v err=%v", fl.Consent, fl.VisibleTo("eve", now), fl.Validate())
	}
	batch := []Atom{fl}
	for _, tier := range []string{"", "small-xyz", "medium-xyz", "large-xyz"} {
		c := FromWisdomCapsule(SpiralCapsule{ID: "c-" + tier, Tier: tier, AuthorID: "alice", Problem: "p", Method: "m", Counterexample: "ce", VerifiedBy: "bob"})
		if c.Consent != nil || c.VisibleTo("eve", now) || !c.VisibleTo("ALICE", now) || c.Validate() != nil {
			t.Errorf("tier %q: consent=%+v eve=%v alice=%v err=%v", tier, c.Consent, c.VisibleTo("eve", now), c.VisibleTo("ALICE", now), c.Validate())
		}
		batch = append(batch, c)
	}
	if _, rep := MergeAtomsFor(nil, batch, MergeOptions{Self: "bob", Now: now}); rep.Added != 0 || rep.SkippedUnauthorized != len(batch) {
		t.Errorf("converted atoms without consent were merged: %+v", rep)
	}
}
