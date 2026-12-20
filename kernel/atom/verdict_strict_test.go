package atom

import "testing"

func factVerdict(v string) Atom {
	return Atom{ID: "f", From: "a", To: "b", Relation: "证据支持", Nature: "事实", Author: "alice",
		Evidence: []Evidence{{Source: "s"}}, Checks: []Check{{Reviewer: "bob", Verdict: v}}}
}

// REVIEW-ATOM1-1 (claude-drain rev1): after the head word only nothing or one whole bracketed note may follow.
func TestVerdictHeadThenOnlyBracketNote(t *testing.T) {
	for _, v := range []string{"过 不了", "pass no", "撑：不", "支持，但证据不足", "通过 但不建议合并", "pass (not really)",
		"ok but wrong", "撑 否", "ok, not ok", "pass - no", "过 没过", "过 x 不", "yes no", "pass\u200b no", "过\t不对",
		"过。", "过!", "通过/不通过", "撑（没过）", "过（Haiku）（不）", "过（Haiku）no", "撑(fail)", "ok (but wrong)", "撑；瘦身后过（两位 Haiku）"} {
		if isAffirmativeVerdict(v) {
			t.Errorf("verdict %q counted as affirmative", v)
		}
		a := factVerdict(v)
		if a.Validate() == nil {
			t.Errorf("fact with verdict %q passed Validate", v)
		}
		if b := a.BondStrength(); b == "强键" {
			t.Errorf("verdict %q gave %s", v, b)
		}
	}
	for _, v := range []string{"过", "撑", "PASS", "ＰＡＳＳ", "通过", "ｏｋ"} {
		if !isAffirmativeVerdict(v) {
			t.Errorf("explicit verdict %q rejected", v)
		}
		if err := factVerdict(v).Validate(); err != nil {
			t.Errorf("fact with verdict %q rejected: %v", v, err)
		}
	}
	// REVIEW-ATOM1-2: a note is still well-formed text, but it affirms only when it names the check's reviewer.
	for v, rev := range map[string]string{"过（Haiku）": "Haiku", "撑 （Carol）": "carol", "pass (codex)": "Codex", "过【Haiku】": "haiku", "撑〔两位 Haiku 判过〕": "两位 Haiku 判过"} {
		if !isAffirmativeVerdict(v) {
			t.Errorf("explicit verdict %q rejected", v)
		}
		if factVerdict(v).Validate() == nil {
			t.Errorf("fact with verdict %q by bob passed Validate", v)
		}
		a := factVerdict(v)
		a.Checks[0].Reviewer = rev
		if err := a.Validate(); err != nil {
			t.Errorf("fact with verdict %q by %s rejected: %v", v, rev, err)
		}
	}
}
