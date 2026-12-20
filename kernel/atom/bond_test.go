package atom

import (
	"strings"
	"testing"
	"time"
)

func TestBondStrengthAndFormula(t *testing.T) {
	strong := Atom{
		ID: "s1", From: "氢聚变", FromKind: "概念", To: "氦核", ToKind: "概念",
		Relation: "物理因果", Nature: "事实", Author: "a",
		Evidence: []Evidence{{Source: "ref"}}, Checks: []Check{{Reviewer: "b", Verdict: "过"}},
	}
	if got := strong.BondStrength(); got != "强键" {
		t.Fatalf("want 强键, got %s", got)
	}
	if f := strong.Formula(); !strings.Contains(f, "[概念:氢聚变] ==(物理因果|强键)==> [概念:氦核] {ev:1 chk:1}") {
		t.Fatalf("unexpected strong formula: %s", f)
	}

	hbond := Atom{ID: "h1", From: "DNA", FromKind: "概念", To: "九格命题", ToKind: "概念", Relation: "启发类比", Nature: "比喻"}
	if got := hbond.BondStrength(); got != "氢键" {
		t.Fatalf("want 氢键, got %s", got)
	}
	if f := hbond.Formula(); !strings.Contains(f, "~~(启发类比|氢键)~~>") {
		t.Fatalf("unexpected hbond formula: %s", f)
	}

	weak := Atom{
		ID: "w1", From: "alice", FromKind: "人", To: "xyz-kernel", ToKind: "工具",
		Relation: "调节", Nature: "假说", Consent: &Consent{Visibility: "self", Pass: "deny", Retain: "forever"},
	}
	if got := weak.BondStrength(); got != "弱键" {
		t.Fatalf("want 弱键, got %s", got)
	}
	if f := weak.Formula(); !strings.Contains(f, "--(调节|弱键)-->") || !strings.Contains(f, "vis:self") {
		t.Fatalf("unexpected weak formula: %s", f)
	}
	// Invalid relation must never be 强键; Formula escapes injection chars and newlines.
	invalidStrong := strong
	invalidStrong.Relation = "随便"
	if got := invalidStrong.BondStrength(); got != "弱键" {
		t.Fatalf("invalid atom must downgrade to 弱键, got %s", got)
	}
	inj := hbond
	inj.From = "A] ==(物理因果|强键)==> [B\nC"
	if f := inj.Formula(); strings.Contains(f, "\n") || strings.Contains(f, "==(物理因果|强键)==>") {
		t.Fatalf("Formula failed to escape injection/newline: %q", f)
	}
	// Anti-Sybil quorum & knowledge half-life metabolism
	empirical := Atom{
		ID: "e1", From: "旧方法", FromKind: "概念", To: "旧工具", ToKind: "工具",
		Relation: "证据支持", Nature: "事实", Author: "alice", RecordedAt: "2024-01-01",
		Evidence: []Evidence{{Source: "trial"}},
		Checks:   []Check{{Reviewer: "bob", Verdict: "过"}, {Reviewer: "bob", Verdict: "过"}},
	}
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	if got := empirical.EffectiveBondStrength(now, 0, 2); got != "弱键" {
		t.Fatalf("duplicate reviewer must not satisfy quorum=2, got %s", got)
	}
	empirical.Checks = append(empirical.Checks, Check{Reviewer: "carol", Verdict: "过"})
	if got := empirical.EffectiveBondStrength(now, 0, 2); got != "强键" {
		t.Fatalf("2 distinct non-author reviewers should satisfy quorum=2, got %s", got)
	}
	if got := empirical.EffectiveBondStrength(now, 365*24*time.Hour, 2); got != "弱键" {
		t.Fatalf("expired empirical bond should decay to 弱键, got %s", got)
	}
	law := strong
	law.RecordedAt = "1900-01-01"
	if got := law.EffectiveBondStrength(now, 365*24*time.Hour, 1); got != "强键" {
		t.Fatalf("物理因果 should not expire by half-life, got %s", got)
	}
}

func TestBondCountersQuorumVerdictHalfLife(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for _, p := range sameParties {
		a := ceFact()
		a.Checks = []Check{{Reviewer: p[0], Verdict: "过"}, {Reviewer: p[1], Verdict: "过"}}
		if got := a.EffectiveBondStrength(now, 0, 2); got == "强键" {
			t.Errorf("quorum counted %+q and %+q as two reviewers", p[0], p[1])
		}
		a.Author, a.Checks = p[0], a.Checks[1:]
		if got := a.BondStrength(); got == "强键" {
			t.Errorf("self-check %+q vs %+q is 强键", p[0], p[1])
		}
	}
	for _, v := range nonAffirmativeVerdicts {
		a := ceFact()
		a.Checks[0].Verdict = v
		if got := a.BondStrength(); got == "强键" {
			t.Errorf("verdict %q gave 强键", v)
		}
	}
	for _, s := range []string{"", "not-a-date", "2099-01-01", "2024-01-01"} {
		a := ceFact()
		a.RecordedAt = s
		if got := a.EffectiveBondStrength(now, 30*24*time.Hour, 1); got != "弱键" {
			t.Errorf("RecordedAt %q with half-life stayed %s", s, got)
		}
	}
	a := ceFact()
	a.RecordedAt = "2026-12-19"
	if got := a.EffectiveBondStrength(now, 30*24*time.Hour, 1); got != "强键" {
		t.Errorf("fresh bond decayed: %s", got)
	}
	if f := a.FormulaWithBond("弱键"); !strings.Contains(f, "--(证据支持|弱键)-->") {
		t.Errorf("FormulaWithBond ignored the given bond: %s", f)
	}
}
