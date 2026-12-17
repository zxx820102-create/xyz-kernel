package healing

import (
	"errors"
	"strings"
	"testing"
)

// 第七拍 PassOn 的测试：每条不变量先一条守规矩能走通，再配反证（故意违反必须被拒、错误要指对）。

var 丁 = Person{ID: "d", Kind: Stranger}

// received 造一个场景：甲写愿，乙看见并送心；返回甲的愿 id、乙给的那颗心 id。
func received(t *testing.T, s *Spiral) (wa, h1 string) {
	t.Helper()
	wa, err := s.Write(甲, "愿大家平安")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Seen(乙, wa); err != nil {
		t.Fatal(err)
	}
	if err := s.GiveHeart(乙, wa); err != nil {
		t.Fatal(err)
	}
	return wa, s.wishes[wa].Hearts[0].ID
}

// 丙的愿，甲已看见（可作传入目的地）。
func target(t *testing.T, s *Spiral, viewer Person) string {
	t.Helper()
	wc, err := s.Write(丙, "愿她好起来")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Seen(viewer, wc); err != nil {
		t.Fatal(err)
	}
	return wc
}

// 不变量 1 只有真人本人能传
func TestPassOn_RealRecipientPasses(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	hid, err := s.PassOn(甲, h1, wc, "")
	if err != nil || hid == "" {
		t.Fatal(hid, err)
	}
	if s.Hearts(wc) != 1 {
		t.Fatal("丙的愿应多一颗心")
	}
}
func TestPassOn_Counter_ProxyAndSystemRefused(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙, 主人)
	wa, h1 := received(t, s)
	wc := target(t, s, 甲)
	_ = s.Seen(乙, wc)
	_, err := s.PassOn(系统, h1, wc, "")
	want(t, err, ErrNotReal) // XYZ 不能代传
	_, err = s.PassOn(Person{ID: "a", Kind: XYZ}, h1, wc, "")
	want(t, err, ErrNotReal) // 冒甲的 id 也不行
	_, err = s.PassOn(乙, h1, wc, "")
	want(t, err, ErrNotReceiver) // 送心的人（或任何别人）不能替收到者传
	_, err = s.PassOn(主人, h1, wc, "")
	want(t, err, ErrNotReceiver) // Owner 也不能代传
	_, err = s.PassOn(丁, h1, wc, "")
	want(t, err, ErrNotCome)
	_, err = s.PassOn(Person{ID: "a", Kind: Owner}, h1, wc, "")
	want(t, err, ErrIdentity)
	_, err = s.PassOn(甲, "h404", wc, "")
	want(t, err, ErrNoHeart)
	if s.Hearts(wc) != 0 || s.Hearts(wa) != 1 {
		t.Fatal("被拒的传不许落任何东西")
	}
	if _, err = s.Invitation(系统, h1); !errors.Is(err, ErrNotReal) {
		t.Fatal("系统不该能发邀请")
	}
	_, err = s.Invitation(乙, h1)
	want(t, err, ErrNotReceiver)
}

// 不变量 2 不传给自己、不传同一条两次
func TestPassOn_Counter_SelfWishRefused(t *testing.T) {
	s := fresh(t, 甲, 乙)
	wa, h1 := received(t, s)
	_, err := s.PassOn(甲, h1, wa, "")
	want(t, err, ErrSelfPass)
	_, err = s.PassOn(甲, h1, "w404", "")
	want(t, err, ErrNoWish)
}
func TestPassOn_Counter_SameWishTwiceRefused(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙, 主人)
	wa, h1 := received(t, s)
	_ = s.Seen(主人, wa)
	_ = s.GiveHeart(主人, wa) // 甲收到第二颗心
	h2 := s.wishes[wa].Hearts[1].ID
	wc := target(t, s, 甲)
	if _, err := s.PassOn(甲, h1, wc, ""); err != nil {
		t.Fatal(err)
	}
	_, err := s.PassOn(甲, h2, wc, "") // 另一颗心，同一人，同一条愿
	want(t, err, ErrPassTwice)
	if s.Hearts(wc) != 1 {
		t.Fatal("第二次不许落")
	}
	// 已经亲手送过心的愿，也不能再靠传多给一颗
	wb, _ := s.Write(乙, "乙的愿")
	_ = s.Seen(甲, wb)
	_ = s.GiveHeart(甲, wb)
	_, err = s.PassOn(甲, h2, wb, "")
	want(t, err, ErrDuplicate)
}
func TestPassOn_Counter_UnseenTargetRefused(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙)
	_, h1 := received(t, s)
	wc, _ := s.Write(丙, "愿")
	_, err := s.PassOn(甲, h1, wc, "") // 没看见就不能传进去，同送心
	want(t, err, ErrUnseen)
}

// 不变量 3 来路可追溯、不凭空多心、无环
func TestPassOn_TraceLeadsBackToFirstHeart(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙, 丁)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	h2, err := s.PassOn(甲, h1, wc, "")
	if err != nil {
		t.Fatal(err)
	}
	wd, _ := s.Write(丁, "丁的愿")
	_ = s.Seen(丙, wd)
	h3, err := s.PassOn(丙, h2, wd, "")
	if err != nil {
		t.Fatal(err)
	}
	chain, err := s.Trace(h3)
	if err != nil || len(chain) != 3 {
		t.Fatalf("链应有 3 颗：%v %v", chain, err)
	}
	if chain[0].ID != h3 || chain[1].ID != h2 || chain[2].ID != h1 || chain[2].Origin != "" {
		t.Fatalf("应 h3→h2→h1，第一颗无来路：%+v", chain)
	}
	if chain[0].From != "c" || chain[1].From != "a" || chain[2].From != "b" {
		t.Fatalf("链上要记清谁传的：%+v", chain)
	}
	first, _ := s.Trace(h1)
	if len(first) != 1 || first[0].Origin != "" {
		t.Fatal("直接送的心就是第一颗")
	}
}
func TestPassOn_Counter_NoMintedHearts(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙, 丁)
	wa, h1 := received(t, s)
	wc := target(t, s, 甲)
	wd, _ := s.Write(丁, "丁的愿")
	_ = s.Seen(甲, wd)
	if _, err := s.PassOn(甲, h1, wc, ""); err != nil {
		t.Fatal(err)
	}
	_, err := s.PassOn(甲, h1, wd, "") // 同一颗心传第二次＝凭空多一颗
	want(t, err, ErrAlreadyPassed)
	if s.Hearts(wd) != 0 {
		t.Fatal("同一颗心只传一次")
	}
	if s.Hearts(wa) != 1 {
		t.Fatal("传出不扣原来的心")
	}
	total := 0
	for _, w := range s.wishes {
		total += len(w.Hearts)
	}
	if total != 2 || len(s.hearts) != 2 {
		t.Fatalf("心总数应只因一次传而 +1：%d %d", total, len(s.hearts))
	}
}

// 成环规则（12-05 主窗放宽，据 VERIFY-PASS-ON-1205 ③）：仍拦"心回到链上同一条愿"；
// 只拦"传回直接送你这颗心的那一位"；链上更早送过心的人可以回敬。
func TestPassOn_Counter_CycleRefused(t *testing.T) {
	// 长链：甲(h1 来自乙)→丙的愿(h2)→丁的愿(h3)。丁不能把心传回链上已有的愿（甲的愿 wa）
	s := fresh(t, 甲, 乙, 丙, 丁)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	h2, err := s.PassOn(甲, h1, wc, "")
	if err != nil {
		t.Fatal(err)
	}
	wd, _ := s.Write(丁, "丁的愿")
	_ = s.Seen(丙, wd)
	h3, err := s.PassOn(丙, h2, wd, "")
	if err != nil {
		t.Fatal(err)
	}
	wa := s.hearts[h1].WishID
	_ = s.Seen(丁, wa)
	_, err = s.PassOn(丁, h3, wa, "")
	want(t, err, ErrCycle) // 回到链上已有的愿（作者甲不是直接送心的人，所以认的是"愿"这一条）
	if s.Hearts(wa) != 1 {
		t.Fatal("成环的传不许落")
	}
	if s.passed[h3] {
		t.Fatal("被拦的心不许记成已传")
	}
}
func TestPassOn_EarlierGiverMayBeThanked(t *testing.T) {
	// 回敬链上更早的人现在允许：丁把心传到乙（h1 的送者、链上更早的人）的另一条愿
	s := fresh(t, 甲, 乙, 丙, 丁)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	h2, _ := s.PassOn(甲, h1, wc, "")
	wd, _ := s.Write(丁, "丁的愿")
	_ = s.Seen(丙, wd)
	h3, _ := s.PassOn(丙, h2, wd, "")
	wb, _ := s.Write(乙, "乙的愿")
	_ = s.Seen(丁, wb)
	nh, err := s.PassOn(丁, h3, wb, "")
	if err != nil || nh == "" {
		t.Fatal("回敬链上更早的人应允许：", nh, err)
	}
	if s.Hearts(wb) != 1 {
		t.Fatal("乙的愿应多一颗心")
	}
	chain, err := s.Trace(nh)
	if err != nil || len(chain) != 4 {
		t.Fatal("来路应仍可追到第一颗（4 颗）：", len(chain), err)
	}
}
func TestPassOn_Counter_DirectGiverRefusedGently(t *testing.T) {
	// 甲←乙(h1)：甲不能把乙直接送来的心传回乙的愿
	s := fresh(t, 甲, 乙, 丙, 丁)
	_, h1 := received(t, s)
	wb, _ := s.Write(乙, "乙的愿")
	_ = s.Seen(甲, wb)
	_, err := s.PassOn(甲, h1, wb, "")
	want(t, err, ErrBackToGiver)
	if errors.Is(err, ErrCycle) {
		t.Fatal("直接回传不应再报成环")
	}
	if s.Hearts(wb) != 0 || s.passed[h1] || len(s.hearts) != 1 {
		t.Fatal("被拦的传不许落任何东西")
	}
	// 乙名下再多一条愿，也一样拦（拦的是"人"）
	wb2, _ := s.Write(乙, "乙的第二个愿")
	_ = s.Seen(甲, wb2)
	_, err = s.PassOn(甲, h1, wb2, "")
	want(t, err, ErrBackToGiver)
	// 拦住后，这颗心仍可传给别人
	wc := target(t, s, 甲)
	if _, err := s.PassOn(甲, h1, wc, ""); err != nil {
		t.Fatal("被拦后仍可传给别人：", err)
	}
	// 链中间的一环也一样：丙收到甲传来的 h2，不能传回直接送心的甲
	h2 := s.wishes[wc].Hearts[0].ID
	wa2, _ := s.Write(甲, "甲的第二个愿")
	_ = s.Seen(丙, wa2)
	_, err = s.PassOn(丙, h2, wa2, "")
	want(t, err, ErrBackToGiver)
}
func TestPassOn_BackToGiverMessageGentleAndPassesEthics(t *testing.T) {
	msg := ErrBackToGiver.Error()
	if err := EthicsCheck(msg); err != nil {
		t.Fatal("提示须过 EthicsCheck：", err)
	}
	if !strings.Contains(msg, "想回敬可以直接送 TA 一颗心") {
		t.Fatal("提示应是温和的回敬指引：", msg)
	}
	for _, w := range urgeWords {
		if strings.Contains(msg, w) {
			t.Fatal("提示不许催：", w)
		}
	}
	if strings.Contains(msg, "成环") {
		t.Fatal("给人的话里不用成环字眼：", msg)
	}
	if _, err := say(msg); err != nil {
		t.Fatal(err)
	}
}
func TestPassOn_TraceErrorsNotAllFoldedToCycle(t *testing.T) {
	// 来路数据坏了：断链报 ErrNoHeart，指针环才报 ErrCycle，不一律报成环
	s := fresh(t, 甲, 乙, 丙)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	h := s.hearts[h1]
	h.Origin = "h404"
	s.hearts[h1] = h
	_, err := s.PassOn(甲, h1, wc, "")
	want(t, err, ErrNoHeart)
	if errors.Is(err, ErrCycle) {
		t.Fatal("断链不是成环")
	}
	h.Origin = h1
	s.hearts[h1] = h
	_, err = s.PassOn(甲, h1, wc, "")
	want(t, err, ErrCycle)
	if s.Hearts(wc) != 0 || s.passed[h1] {
		t.Fatal("出错的传不许落")
	}
}
func TestTrace_Counter_CorruptedLoopDoesNotHang(t *testing.T) {
	s := fresh(t, 甲)
	s.hearts["h1"] = Heart{ID: "h1", Origin: "h2"}
	s.hearts["h2"] = Heart{ID: "h2", Origin: "h1"}
	_, err := s.Trace("h1")
	want(t, err, ErrCycle)
	_, err = s.Trace("h404")
	want(t, err, ErrNoHeart)
}

// 不变量 4 可以不传：邀请不是义务，不催
var urgeWords = []string{"快", "赶紧", "务必", "别忘", "还没", "尽快", "马上", "立刻", "否则", "最后", "错过", "必须", "抓紧", "催", "只剩", "再不", "别让"}

func TestPassOn_InvitationGentleAndDeclineCostsNothing(t *testing.T) {
	s := fresh(t, 甲, 乙)
	wa, h1 := received(t, s)
	before := s.Events()
	hearts := s.Hearts(wa)
	for i := 0; i < 3; i++ { // 问几次都一样，且不改任何状态
		msg, err := s.Invitation(甲, h1)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range urgeWords {
			if strings.Contains(msg, w) {
				t.Fatalf("邀请不许催促，含 %q：%s", w, msg)
			}
		}
		if !strings.Contains(msg, "不传也") {
			t.Fatalf("邀请要明说可以不传：%s", msg)
		}
		if err := EthicsCheck(msg); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Events()) != len(before) || s.Hearts(wa) != hearts || s.passed[h1] {
		t.Fatal("发邀请不许改任何状态")
	}
	// 不传：记得、回来的话都照常，没有扣减、没有"还没传"
	_ = s.Remember(wa)
	r, err := s.Return(甲)
	if err != nil || !r.Completed || r.Hearts != 1 || s.StrangerLoops() != 1 {
		t.Fatalf("不传不扣任何东西：%+v %v", r, err)
	}
	for _, w := range urgeWords {
		if strings.Contains(r.Said, w) {
			t.Fatalf("回来的话不许催传，含 %q：%s", w, r.Said)
		}
	}
}

// 不变量 5 传时附的话过伦理检查
func TestPassOn_NoteGentleAccepted(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	hid, err := s.PassOn(甲, h1, wc, "  愿你被看见  ")
	if err != nil {
		t.Fatal(err)
	}
	if s.hearts[hid].Note != "愿你被看见" {
		t.Fatalf("应记下附言：%+v", s.hearts[hid])
	}
}
func TestPassOn_Counter_ForbiddenNoteRefusedAndNothingLands(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙)
	wa, h1 := received(t, s)
	wc := target(t, s, 甲)
	for _, bad := range []string{"爱能治病", "爱 能 治 病！", "病是缺爱", "愛能治療", "Love cures."} {
		_, err := s.PassOn(甲, h1, wc, bad)
		want(t, err, ErrForbidden)
	}
	_, err := s.PassOn(甲, h1, wc, strings.Repeat("愿", MaxNoteRunes+1))
	want(t, err, ErrNoteTooLong)
	if s.Hearts(wc) != 0 || s.passed[h1] || s.Hearts(wa) != 1 {
		t.Fatal("被拒的传不许落任何东西、也不许用掉这颗心")
	}
	if _, err := s.PassOn(甲, h1, wc, strings.Repeat("愿", MaxNoteRunes)); err != nil { // 边界能过
		t.Fatal(err)
	}
}
