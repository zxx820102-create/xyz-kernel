package kernel

import (
	"crypto/rand"
	"path/filepath"
	"testing"
)

func TestZeroDeadcodeCoverageFloor(t *testing.T) {
	tmp := t.TempDir()

	// 1. DistributedWishSea.ReadPublicWish (hit + miss)
	sea, err := OpenDistributedWishSea(filepath.Join(tmp, "sea"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sea.Close()
	w, err := sea.PostWishDurable("alice", "hope for everyone", "care", true)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := sea.ReadPublicWish(w.ID)
	if !ok || got.ID != w.ID {
		t.Fatalf("ReadPublicWish failed: ok=%v got=%+v", ok, got)
	}
	if _, ok := sea.ReadPublicWish("nonexistent-id"); ok {
		t.Fatalf("expected miss for nonexistent wish")
	}

	// 2. CivilizationNervousSystem.SyncTwoNodesOverLiveTCP
	var mk [32]byte
	_, _ = rand.Read(mk[:])
	ns, err := BootCivilizationNervousSystem(filepath.Join(tmp, "ns"), EnvBalancedMac, &mk)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.Close()
	syncRcpt, err := ns.SyncTwoNodesOverLiveTCP(filepath.Join(tmp, "tcp"))
	if err != nil || syncRcpt.Transferred == 0 {
		t.Fatalf("SyncTwoNodesOverLiveTCP failed: err=%v rcpt=%+v", err, syncRcpt)
	}

	// 3. P2PCareNode.FulfillWish
	node, err := OpenP2PCareNode(filepath.Join(tmp, "node"), "alice")
	if err != nil {
		t.Fatal(err)
	}
	cw, err := node.PostWish("need warm tea", "care")
	if err != nil {
		t.Fatal(err)
	}
	done, err := node.FulfillWish(cw.ID, "bob-id", "bob")
	if err != nil || done.Status != "confirmed" {
		t.Fatalf("FulfillWish failed: err=%v done=%+v", err, done)
	}
}
