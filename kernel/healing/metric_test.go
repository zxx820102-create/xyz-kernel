package healing

import "testing"

// 不变量 6 度量：不靠系统推、陌生人自己走完一圈
func TestMetric_FullSelfWalkedLoopCounts(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	if n := StrangerSelfLoops(s.Events()); n != 0 {
		t.Fatalf("还没传，不算：%d", n)
	}
	if _, err := s.PassOn(甲, h1, wc, ""); err != nil {
		t.Fatal(err)
	}
	if n := StrangerSelfLoops(s.Events()); n != 1 {
		t.Fatalf("甲走完写→看见→收到心→传下去，应为 1：%d", n)
	}
}
func TestMetric_ChainCountsEachStrangerOnce(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙, 丁)
	_, h1 := received(t, s)
	wc := target(t, s, 甲)
	h2, _ := s.PassOn(甲, h1, wc, "")
	wd, _ := s.Write(丁, "丁的愿")
	_ = s.Seen(丙, wd)
	if _, err := s.PassOn(丙, h2, wd, ""); err != nil {
		t.Fatal(err)
	}
	if n := StrangerSelfLoops(s.Events()); n != 2 {
		t.Fatalf("甲、丙各走完一圈，应为 2：%d", n)
	}
}
func TestMetric_Counter_PushedStepsAndNonStrangersDoNotCount(t *testing.T) {
	base := func() []Event {
		return []Event{
			{Type: EvWrite, Actor: "a", ActorKind: Stranger, Wish: "w1"},
			{Type: EvSeen, Actor: "b", ActorKind: Stranger, Wish: "w1"},
			{Type: EvHeart, Actor: "b", ActorKind: Stranger, Wish: "w1", HeartID: "h1"},
			{Type: EvWrite, Actor: "c", ActorKind: Stranger, Wish: "w2"},
			{Type: EvPassOn, Actor: "a", ActorKind: Stranger, Wish: "w2", HeartID: "h2", Origin: "h1"},
		}
	}
	if n := StrangerSelfLoops(base()); n != 1 {
		t.Fatalf("基准应为 1：%d", n)
	}
	// 反证：任何一步是系统推的，都不算
	for i := range base() {
		evs := base()
		evs[i].Pushed = true
		if n := StrangerSelfLoops(evs); n != 0 {
			t.Fatalf("第 %d 步是系统推的，不该算：%d", i, n)
		}
	}
	// 反证：系统代传
	evs := base()
	evs[4].ActorKind = XYZ
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("XYZ 传的不算")
	}
	// 反证：Owner 自己走的不算陌生人一圈
	evs = base()
	evs[0].ActorKind, evs[4].ActorKind = Owner, Owner
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("Owner 的圈不是陌生人一圈")
	}
	// 反证：XYZ 送的心不算收到心
	evs = base()
	evs[2].ActorKind = XYZ
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("XYZ 的心不算")
	}
	// 反证：自己看自己、自己给自己送心
	evs = base()
	evs[1].Actor, evs[2].Actor = "a", "a"
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("自己看自己、自己送自己都不算")
	}
	// 反证：缺被看见 / 没传 / 传给自己的愿 / 目标愿无来历 / 先传后收（顺序错）
	evs = base()
	if StrangerSelfLoops(append(evs[:1:1], evs[2:]...)) != 0 {
		t.Fatal("没被看见就送心，不算")
	}
	if StrangerSelfLoops(base()[:4]) != 0 {
		t.Fatal("没传下去，不算")
	}
	evs = base()
	evs[4].Wish = "w1"
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("传给自己的愿，不算")
	}
	evs = base()
	evs[4].Wish = "w404"
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("目标愿无来历，不算")
	}
	evs = base()
	evs[2], evs[4] = evs[4], evs[2]
	if StrangerSelfLoops(evs) != 0 {
		t.Fatal("先传后收，顺序错，不算")
	}
	// 反证：同一个人重复事件只算一次
	evs = append(base(), base()[1:]...)
	if n := StrangerSelfLoops(evs); n != 1 {
		t.Fatalf("同一人只数一次：%d", n)
	}
}
