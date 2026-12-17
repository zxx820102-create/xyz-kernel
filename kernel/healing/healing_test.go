package healing

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// 约定：每个不变量，先一条"守规矩能走通"的测试，再一条"反证"——故意违反，必须被拒、且指对错误。

var (
	甲  = Person{ID: "a", Kind: Stranger}
	乙  = Person{ID: "b", Kind: Stranger}
	丙  = Person{ID: "c", Kind: Stranger}
	主人 = Person{ID: "owner", Kind: Owner}
	系统 = Person{ID: "xyz", Kind: XYZ}
)

func fresh(t *testing.T, people ...Person) *Spiral {
	t.Helper()
	s := New()
	base := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	n := 0
	s.Now = func() time.Time { n++; return base.Add(time.Duration(n) * time.Minute) }
	for _, p := range people {
		if err := s.Come(p); err != nil {
			t.Fatalf("Come(%v): %v", p, err)
		}
	}
	return s
}

func want(t *testing.T, got, w error) {
	t.Helper()
	if !errors.Is(got, w) {
		t.Fatalf("应得 %v，实得 %v", w, got)
	}
}

// 1 Come
func TestCome_RealPersonEnters(t *testing.T) {
	s := New()
	if err := s.Come(甲); err != nil {
		t.Fatal(err)
	}
	if err := s.Come(主人); err != nil {
		t.Fatal(err)
	}
}
func TestCome_Counter_XYZAndEmptyIDRefused(t *testing.T) {
	s := New()
	want(t, s.Come(系统), ErrNotReal)
	want(t, s.Come(Person{ID: "", Kind: Stranger}), ErrNotCome)
}
func TestCome_Identity_KindCannotChange(t *testing.T) {
	s := fresh(t, 甲)
	if err := s.Come(甲); err != nil { // 同一人再来没问题
		t.Fatal(err)
	}
	want(t, s.Come(Person{ID: "a", Kind: Owner}), ErrIdentity) // 反证：陌生人冒充 Owner
}

// 2 Write
func TestWrite_OK(t *testing.T) {
	s := fresh(t, 甲)
	id, err := s.Write(甲, "  愿大家平安  ")
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	if s.wishes[id].Text != "愿大家平安" {
		t.Fatal("应去掉首尾空白")
	}
}
func TestWrite_Counter_NotComeEmptyTooLong(t *testing.T) {
	s := fresh(t, 甲)
	_, err := s.Write(乙, "没来过")
	want(t, err, ErrNotCome)
	_, err = s.Write(甲, "   ")
	want(t, err, ErrEmpty)
	_, err = s.Write(甲, strings.Repeat("愿", MaxWishRunes+1))
	want(t, err, ErrTooLong)
	if _, err = s.Write(甲, strings.Repeat("愿", MaxWishRunes)); err != nil { // 边界 500 能过
		t.Fatal(err)
	}
}

// 3 医学伦理禁句
func TestEthics_AllowsGentleWords(t *testing.T) {
	for _, ok := range []string{"被看见让人好受一点、有力气一点", "爱不能治病，但陪伴有用", "愿她好起来", "病不是缺爱造成的", "爱不能治疗，但陪伴有用", "愛不能治療，但陪伴有用", "病不是缺愛造成的"} {
		if err := EthicsCheck(ok); err != nil {
			t.Fatalf("不该拒：%q → %v", ok, err)
		}
	}
}
func TestEthics_Counter_ForbiddenRefusedEvenDisguised(t *testing.T) {
	for _, bad := range []string{"爱能治病", "爱 能 治 病！", "要知道病是缺爱", "癌症是缺爱引起的", "缺爱会生病", "Love cures.", "Cancer is lack of love",
		"爱能治疗", "爱 能 治 疗！", "愛能治病", "愛 能 治 療", "癌症是缺愛引起的", "缺愛會生病"} {
		if err := EthicsCheck(bad); !errors.Is(err, ErrForbidden) {
			t.Fatalf("该拒没拒：%q → %v", bad, err)
		}
	}
	s := fresh(t, 甲)
	_, err := s.Write(甲, "我相信爱能治病")
	want(t, err, ErrForbidden)
	if len(s.wishes) != 0 {
		t.Fatal("被拒的愿不许落下任何东西")
	}
}
func TestEthics_SayGateBlocksOutgoing(t *testing.T) {
	if _, err := say("欢迎回来"); err != nil {
		t.Fatal(err)
	}
	_, err := say("别担心，病是缺爱")
	want(t, err, ErrForbidden) // XYZ 自己说的话同样要过门
}

// 4 Seen
func TestSeen_AnotherRealPersonSees(t *testing.T) {
	s := fresh(t, 甲, 乙)
	id, _ := s.Write(甲, "愿")
	if err := s.Seen(乙, id); err != nil {
		t.Fatal(err)
	}
	if !s.wishes[id].seenBy["b"] {
		t.Fatal("应记下 b 看见了")
	}
}
func TestSeen_Counter_SelfXYZUnknownNoWish(t *testing.T) {
	s := fresh(t, 甲, 乙)
	id, _ := s.Write(甲, "愿")
	want(t, s.Seen(甲, id), ErrSelfSeen)
	want(t, s.Seen(系统, id), ErrNotReal)
	want(t, s.Seen(丙, id), ErrNotCome)
	want(t, s.Seen(乙, "w999"), ErrNoWish)
}

// 5 GiveHeart
func TestGiveHeart_OtherRealPersonAfterSeeing(t *testing.T) {
	s := fresh(t, 甲, 乙)
	id, _ := s.Write(甲, "愿")
	_ = s.Seen(乙, id)
	if err := s.GiveHeart(乙, id); err != nil {
		t.Fatal(err)
	}
	if s.Hearts(id) != 1 {
		t.Fatal("应有 1 颗心")
	}
}
func TestGiveHeart_Counter_SelfHeartRefused(t *testing.T) {
	s := fresh(t, 甲)
	id, _ := s.Write(甲, "愿")
	want(t, s.GiveHeart(甲, id), ErrSelfHeart)
	if s.Hearts(id) != 0 {
		t.Fatal("自己送的心不许落")
	}
}
func TestGiveHeart_Counter_XYZHeartRefused(t *testing.T) {
	s := fresh(t, 甲)
	id, _ := s.Write(甲, "愿")
	want(t, s.GiveHeart(系统, id), ErrNotReal)
}
func TestGiveHeart_Counter_UnseenRefused(t *testing.T) {
	s := fresh(t, 甲, 乙)
	id, _ := s.Write(甲, "愿")
	want(t, s.GiveHeart(乙, id), ErrUnseen)
}
func TestGiveHeart_Counter_DuplicateRefused(t *testing.T) {
	s := fresh(t, 甲, 乙)
	id, _ := s.Write(甲, "愿")
	_ = s.Seen(乙, id)
	_ = s.GiveHeart(乙, id)
	want(t, s.GiveHeart(乙, id), ErrDuplicate)
	if s.Hearts(id) != 1 {
		t.Fatal("重复的心不许累加")
	}
}

// 6 Remember
func TestRemember_KeepsOriginalText(t *testing.T) {
	s := fresh(t, 甲)
	id, _ := s.Write(甲, "愿窗外有光")
	if err := s.Remember(id); err != nil {
		t.Fatal(err)
	}
	wid, ok := s.memory["a"] // 干净断言：没记下就报"没记下"，不让 nil 解引用 panic
	if !ok {
		t.Fatal("Remember 之后记忆里应有他这一条，实际没有")
	}
	w, ok := s.wishes[wid]
	if !ok || w == nil {
		t.Fatalf("记忆指向的愿 %q 不存在", wid)
	}
	if w.Text != "愿窗外有光" {
		t.Fatal("记的必须是原文")
	}
}
func TestRemember_SamePersonTwice_KeepsLatest(t *testing.T) {
	// 同一人两次记录，留最近一条（后记的覆盖先记的）；"留最早一条"的变异必须变红
	s := fresh(t, 甲)
	id1, _ := s.Write(甲, "第一句")
	id2, _ := s.Write(甲, "第二句")
	if err := s.Remember(id1); err != nil {
		t.Fatal(err)
	}
	if err := s.Remember(id2); err != nil {
		t.Fatal(err)
	}
	if s.memory["a"] != id2 || len(s.memory) != 1 {
		t.Fatalf("应只留最近一条 %s，实得 %v", id2, s.memory)
	}
	r, err := s.Return(甲)
	if err != nil || !strings.Contains(r.Said, "第二句") || strings.Contains(r.Said, "第一句") {
		t.Fatalf("回来应说出最近记下的那句：%+v %v", r, err)
	}
	// 反过来：先记第二句、再记第一句，则留第一句——看的是"最近一次记"，不是"最新写的"
	if err := s.Remember(id1); err != nil {
		t.Fatal(err)
	}
	if s.memory["a"] != id1 {
		t.Fatalf("后记的应覆盖先记的：想 %s 实得 %s", id1, s.memory["a"])
	}
}
func TestRemember_Counter_NoSuchWish(t *testing.T) {
	s := fresh(t, 甲)
	want(t, s.Remember("w404"), ErrNoWish)
	if len(s.memory) != 0 {
		t.Fatal("没有的愿不许写进记忆")
	}
}

// 7 Return：记得＝他回来时认得出、说得出他上次的愿
func TestReturn_RecallsLastWishVerbatim(t *testing.T) {
	s := fresh(t, 甲)
	_, _ = s.Write(甲, "第一句")
	id2, _ := s.Write(甲, "第二句：愿窗外有光")
	_ = s.Remember(id2)
	r, err := s.Return(甲)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Said, "「第二句：愿窗外有光」") || strings.Contains(r.Said, "第一句") {
		t.Fatalf("应说出他最近那句愿的原文：%s", r.Said)
	}
}
func TestReturn_Counter_NotRememberedOrNotReal(t *testing.T) {
	s := fresh(t, 甲, 乙)
	_, _ = s.Write(甲, "愿") // 写了但没 Remember
	_, err := s.Return(甲)
	want(t, err, ErrNoMemory)
	_, err = s.Return(乙)
	want(t, err, ErrNoMemory)
	_, err = s.Return(系统)
	want(t, err, ErrNotReal)
	_, err = s.Return(丙) // 没来过
	want(t, err, ErrNotCome)
}
func TestReturn_Counter_OutgoingForbiddenPoisonRefused(t *testing.T) {
	// 绕过 Write 直接往记忆里塞一句禁句，Return 说出口前必须拦住
	s := fresh(t, 甲)
	s.wishes["w1"] = &Wish{ID: "w1", Author: "a", Text: "爱能治病", seenBy: map[string]bool{}}
	s.memory["a"] = "w1"
	_, err := s.Return(甲)
	want(t, err, ErrForbidden)
}

// 8 一圈完整＝写过＋另一个真人送了心＋他回来；不假装
func TestLoop_FullLapCounts(t *testing.T) {
	s := New()
	r, err := s.Lap(甲, 乙, "愿今晚安稳")
	if err != nil || !r.Completed || r.Hearts != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if s.StrangerLoops() != 1 {
		t.Fatal("陌生人一圈数应为 1")
	}
}
func TestLoop_Counter_NoHeartNoLoop(t *testing.T) {
	s := fresh(t, 甲)
	id, _ := s.Write(甲, "愿")
	_ = s.Remember(id)
	r, err := s.Return(甲)
	if err != nil || r.Completed || s.StrangerLoops() != 0 {
		t.Fatalf("没有心不算一圈：%+v %v loops=%d", r, err, s.StrangerLoops())
	}
	if strings.Contains(r.Said, "位真人看见并送了心") {
		t.Fatal("没人送心不许假装有")
	}
}
func TestLoop_Counter_SelfHeartAndXYZHeartNeverCompleteLoop(t *testing.T) {
	s := fresh(t, 甲)
	id, _ := s.Write(甲, "愿")
	_ = s.GiveHeart(甲, id)
	_ = s.GiveHeart(系统, id)
	_ = s.Remember(id)
	r, _ := s.Return(甲)
	if r.Completed || s.StrangerLoops() != 0 {
		t.Fatal("自己的心、XYZ 的心都不能让一圈完整")
	}
}
func TestLoop_OwnerHeartCountsForStrangerButOwnerLoopIsNotStrangerLoop(t *testing.T) {
	s := New()
	if _, err := s.Lap(甲, 主人, "愿"); err != nil {
		t.Fatal(err)
	}
	if s.StrangerLoops() != 1 {
		t.Fatal("Owner 送的心让陌生人的圈完整，应计 1")
	}
	s2 := New()
	if _, err := s2.Lap(主人, 甲, "愿"); err != nil {
		t.Fatal(err)
	}
	if s2.StrangerLoops() != 0 {
		t.Fatal("Owner 自己走的圈不是陌生人一圈")
	}
}
func TestLap_Counter_ForbiddenTextStopsWholeLap(t *testing.T) {
	s := New()
	_, err := s.Lap(甲, 乙, "病是缺爱")
	want(t, err, ErrForbidden)
	if s.StrangerLoops() != 0 || len(s.wishes) != 0 {
		t.Fatal("禁句的圈不许留下任何东西")
	}
}
