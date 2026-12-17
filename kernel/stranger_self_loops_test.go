package kernel

import (
	"fmt"
	"testing"
)

// 暖心页的“陌生人自己走完一圈”取数：只重放、不写盘，数字只许偏低、不许偏高。
func TestNodeStrangerSelfLoopsReplaysOnlyRealCompletedLoops(t *testing.T) {
	dir := t.TempDir()
	n := warmNode(t, dir)
	other := warmNode(t, t.TempDir())
	if got := n.StrangerSelfLoops(); got != 0 {
		t.Fatalf("empty node must count 0, got %d", got)
	}
	from := warmPost(t, n, "first")
	to := warmPost(t, other, "second")
	remote, _ := other.Snapshot()
	n.MergeRemoteState(remote)
	if _, err := n.OfferWarmHelp(from.ID, "helper", "hello", ""); err != nil {
		t.Fatal(err)
	}
	if got := n.StrangerSelfLoops(); got != 0 {
		t.Fatalf("offered but not confirmed or passed: want 0, got %d", got)
	}
	if _, err := n.ConfirmWarmCare(from.ID, "thanks"); err != nil {
		t.Fatal(err)
	}
	if got := n.StrangerSelfLoops(); got != 0 {
		t.Fatalf("heart received but not passed on: want 0, got %d", got)
	}
	before, _ := n.Snapshot()
	if _, err := n.OfferWarmHelp(to.ID, "sample", "hi", from.ID); err != nil {
		t.Fatal(err)
	}
	if got := n.StrangerSelfLoops(); got != 1 {
		t.Fatalf("one full loop (write, seen, heart, passed on): want 1, got %d", got)
	}
	// 只读：取数前后节点状态不变；重启读盘后数字一样。
	a, _ := n.Snapshot()
	_ = n.StrangerSelfLoops()
	b, _ := n.Snapshot()
	if len(a.Wishes) != len(b.Wishes) || a.Wishes[from.ID].Clock != b.Wishes[from.ID].Clock || before.Wishes[from.ID].PassedTo != "" {
		t.Fatal("StrangerSelfLoops must not mutate node state")
	}
	if got := warmNode(t, dir).StrangerSelfLoops(); got != 1 {
		t.Fatalf("after restart: want 1, got %d", got)
	}
}

// 红队 RT1 收成正式测试：对端同步来的伪造愿（未确认、凭空写 PassedTo）不许刷高陌生人自循环数。
func TestStrangerSelfLoopsIgnoresForgedPeerPassOn(t *testing.T) {
	n := warmNode(t, t.TempDir())
	before := n.StrangerSelfLoops()
	remote := CareNodeState{NodeID: "peerX", Wishes: map[string]CareWish{}}
	for i := 0; i < 5; i++ {
		x := fmt.Sprintf("fx%d", i)
		y := fmt.Sprintf("fy%d", i)
		remote.Wishes[x] = CareWish{ID: x, AuthorID: fmt.Sprintf("pa%d", i), Text: "想有人陪我散步", CreatedAt: int64(10 + i), Status: "offered", OfferBy: fmt.Sprintf("pc%d", i), PassedTo: y}
		remote.Wishes[y] = CareWish{ID: y, AuthorID: fmt.Sprintf("pb%d", i), Text: "想学做饭", CreatedAt: int64(20 + i), Status: "open"}
	}
	n.MergeRemoteState(remote)
	if after := n.StrangerSelfLoops(); after != before {
		t.Fatalf("forged peer pass-on (offered, not confirmed) inflated stranger loops: %d -> %d", before, after)
	}
}

// 变体：对端伪造“已确认＋带收据”的来源愿，但作者不是本机，同样不计数。
func TestStrangerSelfLoopsIgnoresForgedConfirmedPeerWish(t *testing.T) {
	n := warmNode(t, t.TempDir())
	before := n.StrangerSelfLoops()
	remote := CareNodeState{NodeID: "peerZ", Wishes: map[string]CareWish{}}
	for i := 0; i < 5; i++ {
		x := fmt.Sprintf("gx%d", i)
		y := fmt.Sprintf("gy%d", i)
		remote.Wishes[x] = CareWish{ID: x, AuthorID: fmt.Sprintf("qa%d", i), Text: "想有人陪我散步", CreatedAt: int64(10 + i), Status: "confirmed", OfferBy: fmt.Sprintf("qc%d", i), ReceiptID: fmt.Sprintf("r%d", i), PassedTo: y}
		remote.Wishes[y] = CareWish{ID: y, AuthorID: fmt.Sprintf("qb%d", i), Text: "想学做饭", CreatedAt: int64(20 + i), Status: "open"}
	}
	n.MergeRemoteState(remote)
	if after := n.StrangerSelfLoops(); after != before {
		t.Fatalf("forged confirmed peer wish inflated stranger loops: %d -> %d", before, after)
	}
}
