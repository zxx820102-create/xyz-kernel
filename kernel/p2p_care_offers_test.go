package kernel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func mergeOffers(t *testing.T, dst *P2PCareNode, src CareNodeState) int {
	t.Helper()
	changed, _, err := dst.MergeRemoteStateErr(src)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func offerRace(t *testing.T) (*P2PCareNode, string, []CareNodeState) {
	t.Helper()
	owner := openCare(t, "owner")
	wish := warmPost(t, owner, "one wish")
	base, _ := owner.Snapshot()
	var states []CareNodeState
	for _, name := range []string{"Lin", "Chi", "Min"} {
		n := openCare(t, name)
		mergeOffers(t, n, base)
		if _, e := n.OfferWarmHelp(wish.ID, name, "support from "+name, ""); e != nil {
			t.Fatal(e)
		}
		state, _ := n.Snapshot()
		states = append(states, state)
	}
	return owner, wish.ID, states
}

func TestCareOffersReordered(t *testing.T) {
	_, id, states := offerRace(t)
	left, right := openCare(t, "left"), openCare(t, "right")
	for i := range states {
		mergeOffers(t, left, states[i])
		mergeOffers(t, right, states[len(states)-1-i])
	}
	for i := 0; i < 3; i++ {
		l, _ := left.Snapshot()
		r, _ := right.Snapshot()
		mergeOffers(t, left, r)
		mergeOffers(t, right, l)
	}
	l, _ := left.Wish(id)
	r, _ := right.Wish(id)
	if l != r {
		t.Fatalf("after three bilateral rounds: clock %d vs %d, still showing %q vs %q", l.Clock, r.Clock, l.OfferName, r.OfferName)
	}
}

func TestCareOffersPermuteRestartConfirm(t *testing.T) {
	owner, id, states := offerRace(t)
	// Relay an already joined pair as the owner's first remote update.
	first := openCare(t, "pair")
	mergeOffers(t, first, states[2])
	mergeOffers(t, first, states[0])
	pair, _ := first.Snapshot()
	mergeOffers(t, owner, pair)
	mergeOffers(t, owner, states[1])
	owner = openCareAgain(t, owner)
	want, _ := owner.Wish(id)
	candidates := want.Offers()
	if len(candidates) != 3 || want.Clock != 2 || !validCareOffers(want) {
		t.Fatalf("lost offers: %+v", candidates)
	}
	nodes := []*P2PCareNode{owner}
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		n := openCare(t, "replica")
		for _, idx := range order {
			mergeOffers(t, n, states[idx])
		}
		for _, st := range states {
			if mergeOffers(t, n, st) != 0 {
				t.Fatalf("duplicate changed state %v", order)
			}
		}
		w, _ := n.Wish(id)
		if w != want || careWishDigest(w) != careWishDigest(want) {
			t.Fatalf("divergence: %v", order)
		}
		nodes = append(nodes, n)
	}
	if _, e := owner.ConfirmWarmCare(id, "ok"); !errors.Is(e, ErrCareOfferChoice) {
		t.Fatal("automatic choice")
	}
	if _, e := owner.ConfirmCareReceived(id, owner.ID(), "ok"); !errors.Is(e, ErrCareOfferChoice) {
		t.Fatal("low level automatic choice")
	}
	selected := candidates[2]
	if _, e := first.ConfirmCareReceived(id, owner.ID(), "ok"); e == nil {
		t.Fatal("non-owner signed")
	}
	done, e := owner.ConfirmWarmOffer(id, "thank you", &selected)
	if e != nil || !done.ReceiptVerified() || done.primaryOffer() != selected || done.OtherOffers != "" {
		t.Fatalf("bad receipt: %v", e)
	}
	proof, _ := owner.Snapshot()
	for _, n := range nodes {
		for round := 0; round < 3; round++ {
			mergeOffers(t, n, proof)
			for _, st := range states {
				mergeOffers(t, n, st)
			}
		}
		snap, _ := openCareAgain(t, n).Snapshot()
		if snap.Wishes[id] != done || len(snap.TimebankCredits) != 1 || snap.TimebankCredits[selected.By] != 1 || snap.LoveIndex != 100.68 {
			t.Fatalf("rollback or duplicate credit: %+v", snap)
		}
	}
}

func openCareAgain(t *testing.T, n *P2PCareNode) *P2PCareNode {
	t.Helper()
	again, e := OpenP2PCareNode(n.dir, "again")
	if e != nil {
		t.Fatal(e)
	}
	return again
}

func TestCareOffersBoundAndValidation(t *testing.T) {
	w := CareWish{ID: "w", AuthorID: "author", Status: "offered", Text: "ok", Clock: 2}
	many := make([]CareWish, 0, 20)
	for i := 0; i < 20; i++ {
		x := w
		x.OfferBy = fmt.Sprintf("node-%02d", i)
		many = append(many, x)
	}
	fold := func(xs []CareWish) CareWish {
		out := xs[0]
		for _, o := range xs[1:] {
			out = mergePeerWish(out, o)
		}
		return out
	}
	a := fold(many)
	slices.Reverse(many)
	b := fold(many)
	if a != b || len(a.Offers()) != maxCareOffers || !validCareOffers(a) {
		t.Fatal("unstable bound")
	}
	raw, e := json.Marshal(a)
	var roundTrip CareWish
	if e != nil || json.Unmarshal(raw, &roundTrip) != nil || a != roundTrip {
		t.Fatal("bad JSON round trip")
	}
	raw, _ = json.Marshal(many[0])
	if bytes.Contains(raw, []byte("other_offers")) {
		t.Fatal("legacy wire changed")
	}
	for _, bad := range []CareOffer{{By: "author"}, {By: ""}, {By: "x", Name: "bad\x00"}, {By: "x", Message: strings.Repeat("a", MaxTextRunes+1)}, a.primaryOffer()} {
		x := a
		x.OtherOffers = packCareOffers([]CareOffer{bad})
		n := openCare(t, "validator")
		c, r, err := n.MergeRemoteStateErr(CareNodeState{Wishes: map[string]CareWish{x.ID: x}})
		if c != 0 || r != 1 || err != nil {
			t.Fatalf("invalid alternative not rejected: %d,%d,%v", c, r, err)
		}
	}
	tooMany, _ := json.Marshal(make([]CareOffer, maxCareOffers))
	if json.Unmarshal(tooMany, &a.OtherOffers) == nil {
		t.Fatal("tail over limit accepted")
	}
}

func TestCareOffersFailureRollback(t *testing.T) {
	owner, id, states := offerRace(t)
	for _, s := range states {
		mergeOffers(t, owner, s)
	}
	before, _ := owner.Wish(id)
	choice := before.Offers()[1]
	owner.statePath += "/unwritable"
	if _, e := owner.ConfirmWarmOffer(id, "ok", &choice); !errors.Is(e, ErrCarePersist) {
		t.Fatal("expected persist error")
	}
	after, _ := owner.Snapshot()
	if after.Wishes[id] != before || len(after.TimebankCredits) != 0 || after.LoveIndex != 100 {
		t.Fatal("partial commit")
	}
}
