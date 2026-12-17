package kernel

import "testing"

// A2PROD 第 1/5 件：积分记在帮手的 NodeID 名下；对端只能凭愿主的签名回执让积分生效；
// 本机代帮（peer-*）的确认不进真实互助。
func a2Confirmed(t *testing.T) (alice, bob *P2PCareNode, w CareWish) {
	t.Helper()
	alice, bob = warmNode(t, t.TempDir()), warmNode(t, t.TempDir())
	w = warmPost(t, alice, "请帮我一下")
	remote, _ := alice.Snapshot()
	bob.MergeRemoteState(remote)
	if _, err := bob.OfferWarmHelp(w.ID, "Bob", "我来", ""); err != nil {
		t.Fatal(err)
	}
	remote, _ = bob.Snapshot()
	alice.MergeRemoteState(remote)
	if _, err := alice.ConfirmWarmCare(w.ID, "谢谢 Bob"); err != nil {
		t.Fatal(err)
	}
	return alice, bob, w
}

func TestA2CreditsKeyedByHelperNodeIDAndDerivedFromReceipts(t *testing.T) {
	alice, bob, w := a2Confirmed(t)
	bobID := bob.state.NodeID
	as, _ := alice.Snapshot()
	if as.TimebankCredits[bobID] != 1 || as.TimebankCredits["Bob"] != 0 || len(as.TimebankCredits) != 1 {
		t.Fatalf("积分要记在帮手 NodeID 名下：%v", as.TimebankCredits)
	}
	if as.LoveIndex <= 100 {
		t.Fatalf("真实互助要抬温暖指数：%v", as.LoveIndex)
	}
	// 第三个节点只凭愿主签的回执得到同样的账。
	carol := warmNode(t, t.TempDir())
	carol.MergeRemoteState(as)
	cs, _ := carol.Snapshot()
	if cs.TimebankCredits[bobID] != 1 || cs.LoveIndex != as.LoveIndex {
		t.Fatalf("第三节点按回执现算：credits=%v love=%v", cs.TimebankCredits, cs.LoveIndex)
	}
	// 再同步一次不会重复记。
	carol.MergeRemoteState(as)
	if cs2, _ := carol.Snapshot(); cs2.TimebankCredits[bobID] != 1 {
		t.Fatalf("重复同步多记了：%v", cs2.TimebankCredits)
	}
	// 篡改回信原文：签名对不上，不计分。
	forged := as
	forged.Wishes = map[string]CareWish{w.ID: as.Wishes[w.ID]}
	fw := forged.Wishes[w.ID]
	fw.GratitudeNote = "被改过"
	forged.Wishes[w.ID] = fw
	dave := warmNode(t, t.TempDir())
	dave.MergeRemoteState(forged)
	if ds, _ := dave.Snapshot(); len(ds.TimebankCredits) != 0 || ds.LoveIndex != 100 {
		t.Fatalf("回执被改仍计分：%v love=%v", ds.TimebankCredits, ds.LoveIndex)
	}
}

func TestA2ForgedCreditsAndLoveIndexAreNotMerged(t *testing.T) {
	n := warmNode(t, t.TempDir())
	forged := CareNodeState{NodeID: "ffffffffffffffff", Wishes: map[string]CareWish{},
		TimebankCredits: map[string]float64{"任意名": 999}, LoveIndex: 1e9}
	if changed := n.MergeRemoteState(forged); changed != 0 {
		t.Errorf("伪造的积分/指数让合并报了 %d 处变更", changed)
	}
	s, _ := n.Snapshot()
	if len(s.TimebankCredits) != 0 || s.LoveIndex != 100 {
		t.Errorf("伪造生效：%v love=%v", s.TimebankCredits, s.LoveIndex)
	}
}

func TestA2LocalProxyHelpIsNotRealMutualAid(t *testing.T) {
	n := warmNode(t, t.TempDir())
	w := warmPost(t, n, "自己的愿")
	if _, err := n.OfferWarmHelp(w.ID, "同行者", "我来", ""); err != nil {
		t.Fatal(err)
	}
	got, err := n.ConfirmWarmCare(w.ID, "谢谢")
	if err != nil || got.Status != "confirmed" {
		t.Fatalf("确认本身仍可完成：%v %+v", err, got)
	}
	s, _ := n.Snapshot()
	if s.LoveIndex != 100 || len(s.TimebankCredits) != 0 {
		t.Fatalf("本机代帮抬了指数/积分：love=%v credits=%v", s.LoveIndex, s.TimebankCredits)
	}
	if RealHelp(got) || got.ReceiptVerified() == false {
		t.Fatalf("同机代帮：确认要有愿主签名，但不能算真实互助：real=%v verified=%v", RealHelp(got), got.ReceiptVerified())
	}
}

// 签名不盖 Clock：帮手手里有一份合法回执，就能在第三个节点上来回翻版本
// （真回执 → 篡改版 Clock+1 → 真回执 Clock+2 …）。每翻一圈都不许再记分。
func TestA2ReceiptCannotBeFlippedToFarmCredits(t *testing.T) {
	alice, bob, w := a2Confirmed(t)
	as, _ := alice.Snapshot()
	orig := as.Wishes[w.ID]
	tampered := orig
	tampered.GratitudeNote = "被改过"
	tampered.Clock = orig.Clock + 1
	again := orig
	again.Clock = orig.Clock + 2
	carol := warmNode(t, t.TempDir())
	send := func(v CareWish) {
		carol.MergeRemoteState(CareNodeState{NodeID: "ffffffffffffffff", Wishes: map[string]CareWish{v.ID: v}})
	}
	send(orig)
	for i := 0; i < 3; i++ {
		tampered.Clock += 2
		again.Clock += 2
		send(tampered)
		send(again)
	}
	cs, _ := carol.Snapshot()
	if got := cs.TimebankCredits[bob.state.NodeID]; got != 1 {
		t.Fatalf("来回翻版本刷出了积分：%v（要 1）", got)
	}
	if cs.LoveIndex < 100.67 || cs.LoveIndex > 100.69 {
		t.Fatalf("来回翻版本抬高了温暖指数：%v（要 100.68）", cs.LoveIndex)
	}
	if got := cs.Wishes[w.ID]; got.GratitudeNote != orig.GratitudeNote {
		t.Fatalf("本地那份真回执被篡改版覆盖：%q", got.GratitudeNote)
	}
}
