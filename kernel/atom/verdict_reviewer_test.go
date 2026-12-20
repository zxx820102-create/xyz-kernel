package atom

import "testing"

// REVIEW-ATOM1-2 (claude-drain rev2): a bracketed note counted as affirmative unless it hit the negation
// blacklist, so these negating notes made a fact pass and gave 强键. A note must now equal the reviewer.
func TestVerdictNoteMustNameReviewer(t *testing.T) {
	for _, v := range []string{"撑（有误）", "过（反对）", "过（错）", "过（存在问题）", "撑（无证据）", "过（难说）", "通过（暂缓）",
		"过（有问题，需重做）", "pass (incorrect)", "approve (don't)", "ok (false)", "pass (cannot verify)", "yes (isn't)",
		"pass (invalid)", "approved (retracted)", "pass (wrong)", "过（Ｎｏｔ）", "过（Haiku）", "过（两位 Haiku）", "过（alice）"} {
		a := factVerdict(v)
		if checkAffirms(a.Checks[0]) {
			t.Errorf("verdict %q by bob counted as affirmative", v)
		}
		if a.Validate() == nil {
			t.Errorf("fact with verdict %q by bob passed Validate", v)
		}
		if b := a.BondStrength(); b == "强键" {
			t.Errorf("verdict %q by bob gave %s", v, b)
		}
	}
	for _, v := range []string{"过", "撑", "ＰＡＳＳ", "过（bob）", "过（ＢＯＢ）", "撑 （ Bob ）", "pass (b\u200bob)"} {
		a := factVerdict(v)
		if !checkAffirms(a.Checks[0]) {
			t.Errorf("verdict %q by bob rejected", v)
		}
		if err := a.Validate(); err != nil {
			t.Errorf("fact with verdict %q by bob rejected: %v", v, err)
		}
		if b := a.BondStrength(); b != "强键" {
			t.Errorf("verdict %q by bob gave %s, want 强键", v, b)
		}
	}
	// The bracket must still be a whole note naming the reviewer, and negations still win.
	for _, c := range []Check{{Reviewer: "不", Verdict: "过（不）"}, {Reviewer: "no", Verdict: "pass (no)"}, {Reviewer: "", Verdict: "过（）"}} {
		if checkAffirms(c) {
			t.Errorf("check %+v counted as affirmative", c)
		}
	}
}
