package atom

import (
	"strings"
	"testing"
)

func ceFact() Atom {
	return Atom{ID: "p", From: "A", To: "B", Author: "alice", Nature: "事实", Relation: "证据支持", RecordedAt: "2026-12-01",
		Evidence: []Evidence{{Source: "source"}}, Checks: []Check{{Reviewer: "bob", Verdict: "过"}}}
}

func TestAtomValidateRules(t *testing.T) {
	okFact := Atom{
		ID: "a1", From: "A", To: "B", Relation: "物理因果", Nature: "事实", Author: "alice",
		Evidence: []Evidence{{Source: "wiki", Revision: "r1", Quote: "A caused B"}},
		Checks:   []Check{{Reviewer: "bob", Verdict: "过"}},
		Consent:  &Consent{Visibility: "public", Pass: "allow", Retain: "until 2027-01-01"},
	}
	if err := okFact.Validate(); err != nil {
		t.Fatalf("valid fact rejected: %v", err)
	}
	bad := okFact
	bad.Checks = []Check{{Reviewer: "alice", Verdict: "过"}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "self-check") {
		t.Fatalf("expected self-check rejection, got %v", err)
	}
	bad = okFact
	bad.Evidence = nil
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "降为假说") {
		t.Fatalf("expected demote hint, got %v", err)
	}
	bad = okFact
	bad.Checks = nil
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "降为假说") {
		t.Fatalf("expected demote hint, got %v", err)
	}
	bad = okFact
	bad.Relation = "随便"
	if err := bad.Validate(); err == nil {
		t.Fatal("expected disallowed relation error")
	}
	bad = okFact
	bad.Consent = &Consent{Visibility: "public", Pass: "allow", Retain: "until bad-date"}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected invalid retain date error")
	}
	starWish := Atom{ID: "s1", From: "太阳", FromKind: "事物", To: "许愿", ToKind: "概念", Relation: "发愿", Nature: "无据"}
	if err := starWish.Validate(); err == nil || !strings.Contains(err.Error(), "valence") {
		t.Fatalf("expected valence rejection for star wish, got %v", err)
	}
	timeCause := Atom{ID: "t1", From: "12:00", FromKind: "时刻", To: "下雨", ToKind: "事物", Relation: "物理因果", Nature: "假说"}
	if err := timeCause.Validate(); err == nil || !strings.Contains(err.Error(), "valence") {
		t.Fatalf("expected valence rejection for time cause, got %v", err)
	}
	// Self-stamp normalization (case, whitespace, fullwidth) & empty Author
	for _, tc := range []struct {
		name   string
		author string
		rev    string
	}{
		{"case", "alice", "Alice"},
		{"lead_space", " alice", "alice"},
		{"fullwidth", "alice", "ａｌｉｃｅ"},
		{"empty_author", "", "bob"},
	} {
		a := okFact
		a.Author = tc.author
		a.Checks = []Check{{Reviewer: tc.rev, Verdict: "过"}}
		if err := a.Validate(); err == nil {
			t.Fatalf("self-stamp/empty-author case %s was not rejected", tc.name)
		}
	}
	// Fact threshold: empty evidence, negative/empty/partial verdicts, placeholder reviewer
	for _, tc := range []struct {
		name string
		mod  func(*Atom)
	}{
		{"empty_ev", func(a *Atom) { a.Evidence = []Evidence{{}} }},
		{"neg_verdict", func(a *Atom) { a.Checks = []Check{{Reviewer: "bob", Verdict: "不撑"}} }},
		{"empty_verdict", func(a *Atom) { a.Checks = []Check{{Reviewer: "bob", Verdict: ""}} }},
		{"partial_verdict", func(a *Atom) { a.Checks = []Check{{Reviewer: "bob", Verdict: "半撑"}} }},
		{"fake_non_author", func(a *Atom) { a.Checks = []Check{{Reviewer: "non-author", Verdict: "撑"}} }},
	} {
		a := okFact
		tc.mod(&a)
		if err := a.Validate(); err == nil {
			t.Fatalf("fact threshold case %s was not rejected", tc.name)
		}
	}
	// ToKind valence check & empty Kind skip counting
	badTo := Atom{ID: "bt1", From: "光", FromKind: "概念", To: "12:00", ToKind: "时刻", Relation: "数学推导", Nature: "假说"}
	if err := badTo.Validate(); err == nil || !strings.Contains(err.Error(), "valence") {
		t.Fatalf("expected ToKind valence rejection, got %v", err)
	}
	skipped, err := (Atom{ID: "sk1", From: "A", To: "B", Relation: "物理因果", Nature: "假说"}).ValidateWithStats()
	if err != nil || skipped != 2 {
		t.Fatalf("expected 2 skipped valence checks for empty kinds, got skipped=%d err=%v", skipped, err)
	}
}

// REVIEW-ATOM1-3：规范化后同名的核者不能给作者自核；否定、半撑、前缀词都不算肯定判；未确认核者不算数。
func TestAtomSelfCheckAndVerdictCounters(t *testing.T) {
	for _, p := range sameParties {
		a := ceFact()
		a.Author = p[0]
		a.Checks = []Check{{Reviewer: p[1], Verdict: "过"}}
		if a.Validate() == nil {
			t.Errorf("self-check %+q vs %+q passed", p[0], p[1])
		}
	}
	for _, v := range nonAffirmativeVerdicts {
		a := ceFact()
		a.Checks[0].Verdict = v
		if a.Validate() == nil {
			t.Errorf("fact with verdict %q passed", v)
		}
	}
	for _, rev := range []string{"", "非作者", "Non-Author", "reviewer"} {
		a := ceFact()
		a.Checks = []Check{{Reviewer: rev, Verdict: "过", Reason: "raw"}}
		if a.Validate() == nil {
			t.Errorf("unconfirmed reviewer %q made a 事实", rev)
		}
		a.Nature = "假说"
		if err := a.Validate(); err != nil {
			t.Errorf("unconfirmed check on 假说 should be kept, got %v", err)
		}
	}
	a := ceFact()
	a.Nature = "假说"
	a.Checks = []Check{{Reviewer: "bob"}}
	if err := a.Validate(); err == nil || !strings.Contains(err.Error(), "empty check") {
		t.Errorf("empty check accepted: %v", err)
	}
}
