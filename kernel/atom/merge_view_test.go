package atom

import (
	"fmt"
	"testing"
	"time"
)

// mergeNoSelf merges with no receiving identity, so named atoms are refused.
func mergeNoSelf(local, remote []Atom) ([]Atom, MergeReport) {
	return MergeAtomsFor(local, remote, MergeOptions{})
}

func TestMergeAtomsDecentralizedAndPrivacySafe(t *testing.T) {
	local := []Atom{{ID: "a1", From: "A", To: "B", Relation: "未知", Nature: "假说"}}
	remote := []Atom{
		{ID: "a1", From: "A", To: "B", Relation: "未知", Nature: "假说"},
		{ID: "a2", From: "C", To: "D", Relation: "未知", Nature: "假说", Consent: &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}},
		{ID: "priv", From: "E", To: "F", Relation: "未知", Nature: "假说", Consent: &Consent{Visibility: "self", Pass: "deny", Retain: "forever"}},
		{ID: "bad", From: "G", To: "H", Relation: "非法", Nature: "假说"},
	}
	merged, rep := mergeNoSelf(local, remote)
	if len(merged) != 2 || rep.Added != 1 || rep.SkippedDuplicate != 1 || rep.SkippedPrivate != 1 || rep.SkippedInvalid != 1 {
		t.Fatalf("unexpected merge result len=%d rep=%+v", len(merged), rep)
	}
}

func TestDistillViewContextForksAndRestraint(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	pub := &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}
	atoms := []Atom{
		{ID: "law", From: "氢聚变", To: "氦核", Relation: "物理因果", Nature: "事实", Author: "a", Where: "global", Evidence: []Evidence{{Source: "ref"}}, Checks: []Check{{Reviewer: "b", Verdict: "过"}}},
		{ID: "jp", From: "礼仪", To: "鞠躬", Relation: "未知", Nature: "规约", FromKind: "人", Where: "jp"},
		{ID: "cn1", From: "失眠", To: "呼吸节律", Relation: "证据支持", Nature: "假说", Where: "cn"},
		{ID: "cn2", From: "失眠", To: "写下担忧", Relation: "证据支持", Nature: "假说", Where: "cn"},
	}
	for i := range atoms {
		atoms[i].Consent = pub
	}
	res := DistillView(atoms, ViewOptions{Where: "cn", MaxItems: 2, Now: now})
	if len(res.Surfaced) != 2 || res.Omitted != 1 || res.Surfaced[0].ID != "law" {
		t.Fatalf("expected law first, 2 surfaced, 1 omitted (jp filtered), got %+v", res)
	}
	if len(res.Forks) != 1 || res.Forks[0].From != "失眠" || len(res.Forks[0].Branches) != 1 || res.Forks[0].Total != 2 {
		t.Fatalf("expected 1 fork for 失眠 with 1 of 2 branches shown, got %+v", res.Forks)
	}
	if res = DistillView(atoms, ViewOptions{Where: "cn", MaxItems: 3, Now: now}); len(res.Forks) != 1 || len(res.Forks[0].Branches) != 2 {
		t.Fatalf("expected both fork branches within limit 3, got %+v", res.Forks)
	}
}

func TestMergeConsentAndExpiry(t *testing.T) {
	base := Atom{ID: "m", From: "A", To: "B", Relation: "未知", Nature: "假说"}
	for i, c := range []*Consent{nil,
		{Visibility: "named", Pass: "allow", Retain: "forever"},
		{Visibility: "self", Pass: "deny", Retain: "forever"},
		{Visibility: "public", Pass: "deny", Retain: "forever"},
		{Visibility: "public", Pass: "allow", Retain: "forget-now"},
		{Visibility: "public", Pass: "allow", Retain: "until 2020-01-01"}} {
		a := base
		a.Consent = c
		if _, rep := mergeNoSelf(nil, []Atom{a}); rep.Added != 0 {
			t.Errorf("case %d consent=%+v merged without authorization", i, c)
		}
	}
	ok := base
	ok.Consent = &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}
	if _, rep := mergeNoSelf(nil, []Atom{ok}); rep.Added != 1 {
		t.Errorf("public/allow/forever not merged: %+v", rep)
	}
	prior := ceFact()
	prior.Consent = &Consent{Visibility: "self", Pass: "deny", Retain: "forever"}
	remote := ceFact()
	remote.ID, remote.Author, remote.Supersedes = "next", "remote", prior.ID
	remote.Consent = ok.Consent
	if _, rep := mergeNoSelf([]Atom{prior}, []Atom{remote}); rep.Added != 0 {
		t.Errorf("unauthorized remote supersede merged: %+v", rep)
	}
	remote.Supersedes, remote.ID = "", " "+prior.ID+" "
	if _, rep := mergeNoSelf([]Atom{prior}, []Atom{remote}); rep.Added != 0 {
		t.Errorf("padded duplicate id merged: %+v", rep)
	}
}

func TestViewLimitAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	var rows []Atom
	for i := 0; i < 7; i++ {
		a := ceFact()
		a.ID, a.To = fmt.Sprint(i), fmt.Sprintf("branch-%d", i)
		a.Consent = &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}
		rows = append(rows, a)
	}
	v := DistillView(rows, ViewOptions{MaxItems: 1, Now: now})
	shown := map[string]bool{}
	for _, a := range v.Surfaced {
		shown[a.ID] = true
	}
	for _, f := range v.Forks {
		for _, a := range f.Branches {
			shown[a.ID] = true
		}
	}
	if len(shown) > 1 {
		t.Errorf("MaxItems=1 returned %d atoms via Surfaced+Forks", len(shown))
	}
	for _, r := range []string{"forget-now", "until 2020-01-01"} {
		a := rows[0]
		a.Consent = &Consent{Visibility: "public", Pass: "allow", Retain: r}
		if v := DistillView([]Atom{a}, ViewOptions{Now: now}); len(v.Surfaced) != 0 {
			t.Errorf("retain %q still displayed", r)
		}
	}
}

func TestConsentExpiredAndVisibleTo(t *testing.T) {
	day := time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC)
	c := Consent{Visibility: "named", Pass: "allow", Retain: "until 2026-12-20", Recipients: []string{"Ｂｏｂ"}}
	if c.Expired(day) || !c.Expired(day.Add(time.Minute)) {
		t.Fatal("until D keeps day D and closes at 00:00 UTC of D+1")
	}
	for _, r := range []string{"forget-now", "until bad", "later"} {
		if !(Consent{Retain: r}).Expired(day) {
			t.Errorf("retain %q not treated as closed", r)
		}
	}
	a := Atom{ID: "n", From: "A", To: "B", Relation: "未知", Nature: "假说", Author: "alice", Consent: &c}
	for viewer, want := range map[string]bool{"bob": true, "ALICE": true, "carol": false, "": false} {
		if got := a.VisibleTo(viewer, day); got != want {
			t.Errorf("named VisibleTo(%q)=%v want %v", viewer, got, want)
		}
	}
	a.Consent = nil
	if a.VisibleTo("bob", day) || !a.VisibleTo("alice", day) {
		t.Error("no consent must be visible to the party only")
	}
	if !consentEqual(&c, &Consent{Visibility: "named", Pass: "allow", Retain: "until 2026-12-20", Recipients: []string{"Ｂｏｂ"}}) || consentEqual(&c, nil) {
		t.Error("consentEqual wrong")
	}
}

// Each filter in pendingCorrectionFor gets one correction that breaks only that rule, so
// loosening any single check turns this test red (a record that breaks two rules at once hides it).
func TestPendingCorrectionEachFilterGuardedAlone(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	pub := &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}
	orig := Atom{ID: "meet-9am", From: "Saturday", To: "09:00 North Gate", Relation: "未知", Nature: "假说", Author: "alice", Consent: pub}
	mk := func(id, supersedes string, c *Consent) Atom {
		return Atom{ID: id, From: "Saturday", To: id, Relation: "未知", Nature: "假说", Author: "alice", Supersedes: supersedes, Consent: c}
	}
	cases := []struct {
		name string
		atom Atom
		want bool
	}{
		{"ok-public-allow", mk("ok", "meet-9am", pub), true},
		{"public-but-deny", mk("deny", "meet-9am", &Consent{Visibility: "public", Pass: "deny", Retain: "forever"}), false},
		{"self-but-allow", mk("self", "meet-9am", &Consent{Visibility: "self", Pass: "allow", Retain: "forever"}), false},
		{"expired-only", mk("old", "meet-9am", &Consent{Visibility: "public", Pass: "allow", Retain: "until 2026-12-01"}), false},
		{"target-not-local", mk("ghost", "no-such-local-id", pub), false},
		{"named-other-only", mk("other", "meet-9am", &Consent{Visibility: "named", Pass: "allow", Retain: "forever", Recipients: []string{"carol"}}), false},
	}
	for _, c := range cases {
		_, rep := MergeAtomsFor([]Atom{orig}, []Atom{c.atom}, MergeOptions{Self: "bob", Now: now})
		if got := len(rep.PendingCorrections) == 1; got != c.want {
			t.Errorf("%s: surfaced=%v want %v (%+v)", c.name, got, c.want, rep)
		}
		if rep.Added != 0 || rep.SkippedUnauthorized != 1 {
			t.Errorf("%s: counts changed: %+v", c.name, rep)
		}
	}
}

func TestMergeSurfacesConsentedPendingCorrectionWithoutOverwriting(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	pub := &Consent{Visibility: "public", Pass: "allow", Retain: "forever"}
	orig := Atom{ID: "meet-9am", From: "Saturday", To: "09:00 North Gate", Relation: "未知", Nature: "假说", Author: "alice", Consent: pub}
	corr := Atom{ID: "meet-10am", From: "Saturday", To: "10:00 North Gate", Relation: "未知", Nature: "假说", Author: "alice", Supersedes: "meet-9am", Consent: pub}
	privCorr := Atom{ID: "meet-priv", From: "Saturday", To: "11:00", Relation: "未知", Nature: "假说", Author: "alice", Supersedes: "meet-9am", Consent: &Consent{Visibility: "self", Pass: "deny", Retain: "forever"}}
	namedOther := Atom{ID: "meet-other", From: "Saturday", To: "12:00", Relation: "未知", Nature: "假说", Author: "alice", Supersedes: "meet-9am", Consent: &Consent{Visibility: "named", Pass: "allow", Retain: "forever", Recipients: []string{"carol"}}}

	merged, rep := MergeAtomsFor([]Atom{orig}, []Atom{corr, privCorr, namedOther}, MergeOptions{Self: "bob", Now: now})
	if len(merged) != 1 || merged[0].ID != "meet-9am" {
		t.Fatalf("local sovereignty broken: remote must not overwrite local, got %+v", merged)
	}
	if rep.Added != 0 || rep.SkippedUnauthorized != 3 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if len(rep.PendingCorrections) != 1 {
		t.Fatalf("want exactly 1 consented pending correction, got %+v", rep.PendingCorrections)
	}
	got := rep.PendingCorrections[0]
	if got.RemoteID != "meet-10am" || got.Supersedes != "meet-9am" || got.Author != "alice" {
		t.Fatalf("unexpected pending correction: %+v", got)
	}
}
