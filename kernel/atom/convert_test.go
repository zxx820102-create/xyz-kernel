package atom

import (
	"strings"
	"testing"
)

func TestConverters(t *testing.T) {
	row := []string{"Z0", "F2a", "前暴胀", "暴胀", "", "驱动", "13800", "宇宙", "Inflation", "rev1", "原句直说", "ok", "半撑", "理由", "收", "conjectured to have driven cosmic inflation"}
	a := FromChainRow(row, "物理因果")
	if a.ID != "Z0/F2a" || a.Relation != "物理因果" || a.Nature != "假说" || a.Author != "" || a.Where != "" || a.Consent != nil {
		t.Fatalf("unexpected chain atom (partial should demote to 假说): %+v", a)
	}
	if len(a.Checks) != 1 || a.Checks[0].Reviewer == "non-author" {
		t.Fatalf("FromChainRow must not fabricate non-author reviewer: %+v", a.Checks)
	}
	rowNamed := []string{"Z0", "Z0-2", "A", "B", "", "", "13800", "宇宙", "Page", "rev1", "原句直说", "ok", "撑（两位 Haiku 判过）", "理由", "收", "quote"}
	an := FromChainRow(rowNamed, "物理因果")
	if an.Nature != "假说" || an.Checks[0].Reviewer != "" || an.Checks[0].Verdict != "撑（两位 Haiku 判过）" || an.Validate() != nil {
		t.Fatalf("unconfirmed reviewer must stay empty, raw verdict kept, 假说: %+v", an)
	}
	named := FromChainRow([]string{"Z0", "Z0-3", "A", "B", "", "", "", "", "Page", "", "原句直说", "", "撑（Codex）", "", "", "q"}, "物理因果")
	if named.Checks[0].Reviewer != "Codex" || named.Nature != "假说" {
		t.Fatalf("clean bracketed name should be read, still 假说 without author: %+v", named)
	}
	w := FromWish(PublicWish{ID: "w1", Text: "愿今晚睡个好觉", CreatedAt: "2026-12-20T00:00:00Z", Hearts: 1})
	if w.From != "" || w.FromKind != "" || w.ToKind != "" || w.Relation != "发愿" || w.Nature != "无据" || w.Consent != nil || w.Validate() != nil {
		t.Fatalf("unexpected wish atom (no fabricated defaults): %+v", w)
	}
	v := FromVaultRecord(VaultRecord{ID: "v1", Source: "chat", Role: "user", Text: "私密笔记", Volume: "vol-1"})
	if v.From != "" || v.FromKind != "" || v.ToKind != "" || v.Nature != "无据" || v.Consent != nil || v.Where != "vol-1" || v.Validate() != nil {
		t.Fatalf("unexpected vault atom (aligned to vaultSearchItem, no fabricated defaults): %+v", v)
	}
	small := FromWisdomCapsule(SpiralCapsule{
		ID: "cap1", Tier: "small-xyz", Domain: "healing", AuthorID: "zack",
		Problem: "静默假成功", Method: "终态回滚+轻提示", Counterexample: "200响应不应回滚",
	})
	if small.Validate() != nil || small.BondStrength() != "弱键" || small.Consent.Visibility != "self" {
		t.Fatalf("unexpected small capsule atom: %+v bond=%s", small, small.BondStrength())
	}
	med := FromWisdomCapsule(SpiralCapsule{
		ID: "cap1", Tier: "medium-xyz", Domain: "healing", AuthorID: "zack",
		Problem: "静默假成功", Method: "终态回滚+轻提示", Counterexample: "200响应不应回滚",
		VerifiedBy: "peer-rev", ABGainPct: 14.5,
	})
	if med.Validate() != nil || med.BondStrength() != "强键" || med.Consent.Visibility != "public" || !strings.Contains(med.Formula(), "==(证据支持|强键)==>") {
		t.Fatalf("unexpected medium capsule atom: %+v formula=%s", med, med.Formula())
	}
	fail := FromFailedLesson(SpiralFailure{CapsuleID: "cap2", Domain: "healing", Reason: "counterexample_failed"})
	if fail.Validate() != nil || fail.Nature != "风险" || fail.BondStrength() != "弱键" {
		t.Fatalf("unexpected failed lesson atom: %+v", fail)
	}
}

func TestChainConverterNoGuessing(t *testing.T) {
	for _, tc := range []struct{ col13, reviewer string }{
		{"撑（Alice）", "Alice"}, {"撑（非 Codex 核）", ""}, {"撑（pB 转述，Haiku 核）", ""}, {"半撑（Haiku）", "Haiku"}, {"Haiku 两家非作者复核：过", ""},
	} {
		c := make([]string, 16)
		c[0], c[1], c[8], c[10], c[12], c[15] = "S", "1", "source", "原句直说", tc.col13, "q"
		a := FromChainRow(c, "证据支持")
		if err := a.Validate(); err != nil {
			t.Errorf("col13=%q: converter produced invalid atom: %v", tc.col13, err)
		}
		if a.Nature == "事实" {
			t.Errorf("col13=%q: chain row without author marked 事实", tc.col13)
		}
		if len(a.Checks) != 1 || a.Checks[0].Reviewer != tc.reviewer || a.Checks[0].Verdict != tc.col13 {
			t.Errorf("col13=%q: checks=%+v want reviewer %q and raw verdict kept", tc.col13, a.Checks, tc.reviewer)
		}
	}
}
