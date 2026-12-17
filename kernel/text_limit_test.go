package kernel

import (
	"errors"
	"strings"
	"testing"
)

// TT-03：愿、互助留言、私信文本最多 2000 个字符（按 rune 数）。
func TestTextLimit2000Runes(t *testing.T) {
	n, err := OpenP2PCareNode(t.TempDir(), "我")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.PostWish("a", strings.Repeat("愿", 2000)); err != nil {
		t.Fatalf("2000 字的愿应通过：%v", err)
	}
	if _, err := n.PostWish("a", strings.Repeat("愿", 2001)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("2001 字的愿应 ErrTooLong，得到 %v", err)
	}
	// 按 rune 不按字节：2000 个 3 字节汉字是 6000 字节仍通过（上面已证）；2001 个 ASCII 也要拒。
	if _, err := n.PostWish("a", strings.Repeat("a", 2001)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("2001 个 ASCII 应 ErrTooLong，得到 %v", err)
	}
	w, err := n.PostWish("a", "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.OfferHelp(w.ID, "h1", "h", strings.Repeat("帮", 2001)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("2001 字互助留言应 ErrTooLong，得到 %v", err)
	}
	if _, err := n.OfferHelp(w.ID, "h1", "h", strings.Repeat("帮", 2000)); err != nil {
		t.Fatalf("2000 字互助留言应通过：%v", err)
	}
	dm, err := NewDirectChannel("alice", "bob")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dm.Send("alice", []byte(strings.Repeat("字", 2001))); !errors.Is(err, ErrTooLong) {
		t.Fatalf("2001 字私信应 ErrTooLong，得到 %v", err)
	}
	if _, err := dm.Send("alice", []byte(strings.Repeat("字", 2000))); err != nil {
		t.Fatalf("2000 字私信应通过：%v", err)
	}
	if len(dm.Messages) != 1 {
		t.Fatalf("被拒的私信不该留下痕迹，Messages=%d", len(dm.Messages))
	}
}

// 合并 HEAL1 后暖应用的留言走 OfferWarmHelp（不再经 OfferHelp）：同一条 2000 字上限要在这条入口上也守住。
func TestOfferWarmHelpKeepsTextLimit(t *testing.T) {
	n, err := OpenP2PCareNode(t.TempDir(), "我")
	if err != nil {
		t.Fatal(err)
	}
	w, err := n.PostWarmWish("a", "愿大家都好")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.OfferWarmHelp(w.ID, "客", strings.Repeat("帮", 2001), ""); !errors.Is(err, ErrTooLong) {
		t.Fatalf("2001 字留言应 ErrTooLong，得到 %v", err)
	}
}
