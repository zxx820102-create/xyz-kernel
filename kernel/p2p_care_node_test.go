package kernel

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestMergeRemoteStateProtectsLocalWishes(t *testing.T) {
	merge := func(n *P2PCareNode, w CareWish) int {
		return n.MergeRemoteState(CareNodeState{Wishes: map[string]CareWish{w.ID: w}})
	}

	t.Run("unknown_local_wish", func(t *testing.T) {
		n := warmNode(t, t.TempDir())
		local, _ := n.Snapshot()
		w := CareWish{ID: "unknown", AuthorID: local.NodeID, Status: "open", Clock: 1}
		changed := merge(n, w)
		got, _ := n.Snapshot()
		if _, exists := got.Wishes[w.ID]; exists || changed != 0 {
			t.Fatalf("peer added a locally authored wish: exists=%t changed=%d", exists, changed)
		}
	})

	t.Run("author_change", func(t *testing.T) {
		n := warmNode(t, t.TempDir())
		local := warmPost(t, n, "original")
		peer := local
		peer.AuthorID = "other"
		peer.Clock++
		changed := merge(n, peer)
		got, _ := n.Snapshot()
		if got.Wishes[local.ID] != local || changed != 0 {
			t.Fatalf("author change altered local wish: author=%q changed=%d", got.Wishes[local.ID].AuthorID, changed)
		}
	})

	for _, status := range []string{"offered", "confirmed"} {
		t.Run("new_offer_on_"+status, func(t *testing.T) {
			n := warmNode(t, t.TempDir())
			offer := warmPost(t, n, "original")
			offer.Status, offer.OfferBy, offer.OfferName = "offered", "first", "First"
			offer.Clock++
			changed := merge(n, offer)
			got, _ := n.Snapshot()
			if changed != 1 || got.Wishes[offer.ID] != offer {
				t.Fatal("open wish did not accept the first offer")
			}
			want := offer
			if status == "confirmed" {
				var err error
				want, err = n.ConfirmCareReceived(offer.ID, offer.AuthorID, "thanks")
				if err != nil || want.Status != "confirmed" || want.ReceiptID == "" {
					t.Fatalf("could not confirm first offer: %v", err)
				}
			}
			offer.OfferBy, offer.OfferName = "second", "Second"
			offer.Clock = want.Clock + 1
			changed = merge(n, offer)
			got, _ = n.Snapshot()
			if w := got.Wishes[offer.ID]; w != want || changed != 0 {
				t.Fatalf("second offer altered %s wish: status=%s offer_by=%q changed=%d", status, w.Status, w.OfferBy, changed)
			}
		})
	}
}

func TestTwoRealP2PCareNodesSyncMutualAidTimebank(t *testing.T) {
	// 1. Boot TWO independent persistent P2P Care Nodes (Alice & Bob on separate disks & servers!)
	aliceDir := t.TempDir()
	alice, err := OpenP2PCareNode(aliceDir, "Alice")
	if err != nil {
		t.Fatalf("OpenP2PCareNode Alice: %v", err)
	}
	// Verify persistent cryptographic identity survives restart!
	aliceReopened, err := OpenP2PCareNode(aliceDir, "Alice")
	if err != nil || aliceReopened.state.NodeID != alice.state.NodeID {
		t.Fatalf("persistent Ed25519 identity changed across restart: %s != %s", alice.state.NodeID, aliceReopened.state.NodeID)
	}
	bob, err := OpenP2PCareNode(t.TempDir(), "Bob")
	if err != nil {
		t.Fatalf("OpenP2PCareNode Bob: %v", err)
	}

	bobMux := http.NewServeMux()
	bobMux.HandleFunc("/p2p/sync", bob.SyncHandler)
	bobSrv := httptest.NewServer(bobMux)
	defer bobSrv.Close()

	// 2. Alice posts a real wish locally -> syncs over live HTTP/TCP to Bob's node
	w, err := alice.PostWish("Alice", "Need help translating a pediatric guide for my family")
	if err != nil {
		t.Fatalf("Alice PostWish: %v", err)
	}
	if _, err := alice.SyncWithPeer(bobSrv.URL); err != nil {
		t.Fatalf("SyncWithPeer Alice->Bob: %v", err)
	}
	// Bob MUST now see Alice's wish!
	_, bobWishes := bob.Snapshot()
	if len(bobWishes) != 1 || bobWishes[0].ID != w.ID {
		t.Fatalf("Bob did not receive Alice's wish: %+v", bobWishes)
	}

	// 3. Two-Step Anti-Gaming Confirmation:
	//    - Self-offer MUST be rejected
	//    - Bob offers help (Stage 1) -> 0 credits minted yet!
	//    - Bob CANNOT self-confirm Alice's wish (ERR_ONLY_WISH_MAKER_MAY_CONFIRM)!
	//    - ONLY Alice (the wish-maker) confirms gratitude -> credits circulate & LHI rises!
	if _, err := alice.OfferHelp(w.ID, alice.state.NodeID, "Alice", "self"); err == nil {
		t.Fatalf("expected ERR_SELF_FULFILL_FORBIDDEN")
	}
	if _, err := bob.OfferHelp(w.ID, bob.state.NodeID, "Bob", "Here is the translated pediatric guide!"); err != nil {
		t.Fatalf("Bob OfferHelp: %v", err)
	}
	if _, err := bob.ConfirmCareReceived(w.ID, bob.state.NodeID, "fake self-confirm"); err == nil {
		t.Fatalf("expected ERR_ONLY_WISH_MAKER_MAY_CONFIRM when helper tries to self-confirm!")
	}
	// Even a peer claiming Alice's ID cannot confirm her wish via sync.
	remote, _ := bob.Snapshot()
	fake := remote.Wishes[w.ID]
	fake.Status, fake.ReceiptID, fake.Clock = "confirmed", "fake", 99
	remote.Wishes[w.ID] = fake
	if alice.MergeRemoteState(remote) != 0 {
		t.Fatal("accepted remote confirmation of local wish")
	}

	// 4. Sync Bob's offer to Alice. Only Alice confirms, then Bob receives the receipt.
	changed, err := alice.SyncWithPeer(bobSrv.URL)
	if err != nil || changed == 0 {
		t.Fatalf("second sync failed: changed=%d err=%v", changed, err)
	}
	receipt, err := alice.ConfirmCareReceived(w.ID, w.AuthorID, "Thank you so much Bob!")
	if err != nil || receipt.ReceiptID == "" {
		t.Fatalf("Alice ConfirmCareReceived: %v", err)
	}
	if _, err := alice.SyncWithPeer(bobSrv.URL); err != nil {
		t.Fatal(err)
	}
	bobSnap, _ := bob.Snapshot()
	if bobSnap.Wishes[w.ID] != receipt || bobSnap.TimebankCredits[bob.state.NodeID] != 1 {
		t.Fatal("Bob did not receive Alice's confirmation")
	}
	aliceSnap, _ := alice.Snapshot()
	if aliceSnap.Wishes[w.ID].HelperName != "Bob" || aliceSnap.TimebankCredits[bob.state.NodeID] != 1.0 || aliceSnap.LoveIndex <= 100.0 {
		t.Fatalf("Alice lost her verified care receipt: %+v", aliceSnap)
	}

	// 5. Sovereign Pocket Export (.xyz v2.0)
	outXYZ := filepath.Join(t.TempDir(), "alice-pocket.xyz")
	if _, err := alice.ExportPocketXYZ(outXYZ); err != nil {
		t.Fatalf("ExportPocketXYZ: %v", err)
	}
	if _, _, _, err := ImportAndVerifyCapsule(outXYZ); err != nil {
		t.Fatalf("re-verify pocket .xyz failed: %v", err)
	}
	t.Logf("LIVE 2-NODE P2P CARE NETWORK: Alice<->Bob converged | Bob_Timebank=%.1fh | LHI=%.2f | Pocket=.xyz_v2_OK",
		aliceSnap.TimebankCredits[bob.state.NodeID], aliceSnap.LoveIndex)
}
