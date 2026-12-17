package kernel

import (
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

func warmNode(t *testing.T, dir string) *P2PCareNode {
	t.Helper()
	n, err := OpenP2PCareNode(dir, "sample")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func warmPost(t *testing.T, n *P2PCareNode, text string) CareWish {
	t.Helper()
	w, err := n.PostWarmWish("", text)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestWarmWeavePassOnceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	n := warmNode(t, dir)
	other := warmNode(t, t.TempDir())
	from := warmPost(t, n, "first")
	self := warmPost(t, n, "also mine")
	to := warmPost(t, other, "second")
	next := warmPost(t, other, "third")
	remote, _ := other.Snapshot()
	n.MergeRemoteState(remote)
	if _, err := n.OfferWarmHelp(from.ID, "helper", "hello", ""); err != nil {
		t.Fatal(err)
	}
	pass := func(target, msg string) error {
		_, err := n.OfferWarmHelp(target, "sample", msg, from.ID)
		return err
	}
	if err := pass(to.ID, "hi"); err != healing.ErrNotReceiver {
		t.Fatal(err)
	}
	if w, err := n.ConfirmWarmCare(from.ID, "thanks"); err != nil || w.ReceiptID == "" {
		t.Fatal(err)
	}
	if err := pass(self.ID, "hi"); err != healing.ErrSelfSeen {
		t.Fatal(err)
	}
	if err := pass(to.ID, strings.Repeat("a", 201)); err != healing.ErrNoteTooLong {
		t.Fatal(err)
	}
	if err := pass(to.ID, "hi"); err != nil {
		t.Fatal(err)
	}
	n = warmNode(t, dir)
	if err := pass(next.ID, "again"); err != healing.ErrAlreadyPassed {
		t.Fatal(err)
	}
	got, _ := n.Snapshot()
	if got.Wishes[from.ID].PassedTo != to.ID || got.Wishes[to.ID].Status != "offered" || got.Wishes[to.ID].OfferBy != got.NodeID || got.Wishes[next.ID].Status != "open" || got.TimebankCredits["sample"] != 0 {
		t.Fatal("onward offer minted help or lost provenance")
	}
	other.MergeRemoteState(got)
	if _, err := other.ConfirmWarmCare(to.ID, "thank you"); err != nil {
		t.Fatal(err)
	}
	if _, err := other.OfferWarmHelp(self.ID, "other", "hi", to.ID); err != healing.ErrBackToGiver {
		t.Fatal("direct return accepted", err)
	}
}

func TestWarmWeaveRejectsBeforeMutation(t *testing.T) {
	n := warmNode(t, t.TempDir())
	bad := "Love cures."
	if _, err := n.PostWarmWish(bad, "hello"); err != healing.ErrForbidden {
		t.Fatal(err)
	}
	if _, err := n.PostWarmWish("", bad); err != healing.ErrForbidden {
		t.Fatal(err)
	}
	w := warmPost(t, n, "one")
	if _, err := n.OfferWarmHelp(w.ID, bad, "ok", ""); err != healing.ErrForbidden {
		t.Fatal(err)
	}
	if _, err := n.OfferWarmHelp(w.ID, "a", bad, ""); err != healing.ErrForbidden {
		t.Fatal(err)
	}
	if _, err := n.OfferWarmHelp("missing", "a", "ok", ""); err == nil {
		t.Fatal("unknown offer")
	}
	if _, err := n.OfferWarmHelp(w.ID, "a", "ok", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ConfirmWarmCare(w.ID, bad); err != healing.ErrForbidden {
		t.Fatal(err)
	}
	snap, list := n.Snapshot()
	if len(list) != 1 || list[0].Status != "offered" || len(snap.TimebankCredits) != 0 {
		t.Fatal("bad input changed state")
	}
}

func TestWarmPassStorageFailureDoesNotSpendHeart(t *testing.T) {
	n := warmNode(t, t.TempDir())
	peer := warmNode(t, t.TempDir())
	from := warmPost(t, n, "from")
	to := warmPost(t, peer, "to")
	remote, _ := peer.Snapshot()
	n.MergeRemoteState(remote)
	if _, err := n.OfferWarmHelp(from.ID, "helper", "hi", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ConfirmWarmCare(from.ID, "thanks"); err != nil {
		t.Fatal(err)
	}
	// Force an invalid parent without touching any real storage.
	n.statePath = n.statePath + "/unwritable"
	if _, err := n.OfferWarmHelp(to.ID, "sample", "hi", from.ID); err == nil {
		t.Fatal("expected persistence error")
	}
	snap, _ := n.Snapshot()
	if snap.Wishes[from.ID].PassedTo != "" || snap.Wishes[to.ID].Status != "open" {
		t.Fatal("partial pass")
	}
}

func TestMergePassedToUnion(t *testing.T) {
	// Each snapshot knows about a different onward pass. The later clock
	// controls the other fields, never whether a heart has been spent.
	// P2PLIM：同伴来的愿现在要过 ValidateWarmWish，空正文会被拒，所以夹具要带一句话。
	// A2CODE：同伴来的"已确认"现在要有作者签名，没有就降级；PassedTo 的并集与状态无关，夹具改用 offered。
	a := CareWish{ID: "a", AuthorID: "peer", Text: "愿", Status: "offered", Clock: 4, PassedTo: "x"}
	b := CareWish{ID: "b", AuthorID: "peer", Text: "愿", Status: "offered", Clock: 4}
	left := CareNodeState{Wishes: map[string]CareWish{"a": a, "b": b}}
	newA, newB := a, b
	newA.Clock, newA.PassedTo = 9, ""
	newB.PassedTo = "y"
	right := CareNodeState{Wishes: map[string]CareWish{"a": newA, "b": newB}}
	for _, pair := range [][2]CareNodeState{{left, right}, {right, left}} {
		dir := t.TempDir()
		n := warmNode(t, dir)
		n.MergeRemoteState(pair[0])
		n.MergeRemoteState(pair[1])
		n = warmNode(t, dir)
		got, _ := n.Snapshot()
		wantA := a
		wantA.Clock = newA.Clock
		if got.Wishes["a"] != wantA || got.Wishes["b"] != newB {
			t.Errorf("lost pass or clock after restart: %+v", got.Wishes)
		}
		if n.MergeRemoteState(left) != 0 || n.MergeRemoteState(right) != 0 {
			t.Error("replaying a merged snapshot changed state")
		}
	}
}
