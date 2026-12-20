package atom

import (
	"testing"
)

// sameParties must normalize to one identity key (REVIEW-ATOM1-3: oﬃce、零宽空格、组合符都曾被当成两个人)。
var sameParties = [][2]string{{"bob", "BOB"}, {"bob", " ＢＯＢ　"}, {"Bob Lee", "Bob\t  Lee"}, {"bob", "b\u200bob"},
	{"bob", "\ufeffbob\u2060"}, {"office", "oﬃce"}, {"é", "e\u0301"}, {"a\u0323\u0301", "a\u0301\u0323"}, {"kg", "㎏"},
	{"1", "①"}, {"한", "\u1112\u1161\u11ab"}, {"bob", "bob\ufe0f"}, {"ǆ", "Dž"}, {"bob", "b\u034fob"}, {"ᾳ", "α\u0345"}}

func TestNormPartyEquivalence(t *testing.T) {
	for _, p := range sameParties {
		if normParty(p[0]) != normParty(p[1]) {
			t.Errorf("normParty(%+q)=%+q != normParty(%+q)=%+q", p[0], normParty(p[0]), p[1], normParty(p[1]))
		}
	}
	for _, p := range [][2]string{{"bob", "hasani"}, {"bob", "b ob"}, {"bob", "bób"}, {"alice", "alicé"}} {
		if normParty(p[0]) == normParty(p[1]) {
			t.Errorf("distinct parties %+q and %+q collapsed", p[0], p[1])
		}
	}
	if got := normParty("  ＡＬＩＣＥ\u3000 Lee "); got != "alice lee" {
		t.Errorf("trim/collapse: %q", got)
	}
}

var nonAffirmativeVerdicts = []string{"过不了", "支持不足", "pass? no", "不通过", "半撑", "不撑", "", "过分", "okay?", "撑（但存疑）", "passive", "撑（部分）", "撑；瘦身后过（两位 Haiku）", "过 不了", "pass no"}

func TestVerdictExplicitWords(t *testing.T) {
	for _, v := range nonAffirmativeVerdicts {
		if isAffirmativeVerdict(v) {
			t.Errorf("verdict %q counted as affirmative", v)
		}
	}
	for _, v := range []string{"过", "撑", "撑（Haiku）", "过（Codex）", "PASS", "通过", "ｏｋ"} {
		if !isAffirmativeVerdict(v) {
			t.Errorf("explicit verdict %q rejected", v)
		}
	}
}
