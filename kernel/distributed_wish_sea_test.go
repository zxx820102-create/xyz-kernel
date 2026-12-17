package kernel

import (
	"crypto/sha256"
	"path/filepath"
	"testing"
)

func TestDistributedWishSeaPersistencePrivacyBoundaryAndMerkleSync(t *testing.T) {
	keyA := sha256.Sum256([]byte("node-A-personal-key"))
	keyB := sha256.Sum256([]byte("node-B-personal-key"))
	dirA := filepath.Join(t.TempDir(), "nodeA")
	dirB := filepath.Join(t.TempDir(), "nodeB")

	nodeA, err := OpenDistributedWishSea(dirA, &keyA)
	if err != nil {
		t.Fatalf("open A: %v", err)
	}
	// Node A posts 1 PUBLIC wish and 1 PRIVATE wish
	pubW, err := nodeA.PostWishDurable("alice", "healing/calm", "Wish for peaceful rest for everyone tonight", true)
	if err != nil {
		t.Fatalf("post pub: %v", err)
	}
	privW, err := nodeA.PostWishDurable("alice", "private/journal", "My secret personal diary entry", false)
	if err != nil {
		t.Fatalf("post priv: %v", err)
	}
	_ = nodeA.Close()

	// Cold restart Node A from disk -> public wish AND private encrypted wish both survive!
	nodeA2, err := OpenDistributedWishSea(dirA, &keyA)
	if err != nil {
		t.Fatalf("reopen A: %v", err)
	}
	defer nodeA2.Close()
	if _, err := nodeA2.store.GetPrivate("priv_wish/" + privW.ID); err != nil {
		t.Fatalf("private wish lost after restart: %v", err)
	}

	// Node B boots independently and syncs PUBLIC Wish Sea with Node A via Merkle Delta Sync
	nodeB, err := OpenDistributedWishSea(dirB, &keyB)
	if err != nil {
		t.Fatalf("open B: %v", err)
	}
	defer nodeB.Close()
	_, _ = nodeB.commons.RegisterOffer("helper-bob", "healing/calm", 5)

	stats := SyncPublicWishSea(nodeA2, nodeB)
	if !stats.Converged || stats.DeltaKeysSent != 1 {
		t.Fatalf("sync failed: %+v", stats)
	}
	// CRITICAL PRIVACY CHECK: Node B MUST receive pubW and MUST NEVER see privW!
	matches, err := nodeB.commons.MatchHelpers(pubW.ID)
	if err != nil || len(matches) != 1 {
		t.Fatalf("Node B failed to match synced public wish: matches=%+v err=%v", matches, err)
	}
	if _, leaked := nodeB.pubTrie.items["wish/"+privW.ID]; leaked {
		t.Fatalf("CRITICAL PRIVACY LEAK: private wish entered public Merkle sync!")
	}

	// Alice confirms Bob helped -> re-sync converges both nodes to identical fulfillment root!
	if _, err := nodeA2.ConfirmFulfilledDurable(pubW.ID, "alice", "helper-bob"); err != nil {
		t.Fatalf("confirm fulfilled: %v", err)
	}
	stats2 := SyncPublicWishSea(nodeA2, nodeB)
	if !stats2.Converged || nodeA2.PublicRootHex() != nodeB.PublicRootHex() {
		t.Fatalf("post-fulfillment sync failed")
	}

	// Export converged public Wish Sea into a portable universal .xyz v2.0 capsule & verify!
	xyzOut := filepath.Join(t.TempDir(), "wish_sea.xyz")
	capObj, err := nodeB.ExportPublicSeaToXYZ(xyzOut, "node-B")
	if err != nil {
		t.Fatalf("export wish sea .xyz: %v", err)
	}
	if _, _, _, err := ImportAndVerifyCapsule(xyzOut); err != nil {
		t.Fatalf("verify wish sea .xyz failed: %v", err)
	}

	t.Logf("DISTRIBUTED WISH SEA (4-MODULE LEGO FUSION) PASS: public_synced=1 | private_leaked=0 | converged_root=%s | .xyz_capsule_root=%s",
		nodeB.PublicRootHex(), capObj.RootMerkleHex[:12])
}
