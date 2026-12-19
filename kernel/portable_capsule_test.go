package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zxx820102-create/xyz-kernel/kernel/capsule"
)

// Only the envelope tests need the uncompressed, partially checked payload.
func verifyAndGunzipCapsule(raw []byte) ([]byte, error) { return capsule.VerifyAndGunzip(raw) }

func TestUniversalXYZv2CollisionFixEd25519DAGAndZipSlipGuards(t *testing.T) {
	dir := t.TempDir()
	xyzPath := filepath.Join(dir, "civilization_v2.xyz")

	// 1. EXACT REGRESSION TEST for the ChatGPT-reproduced delimiter collision attack:
	//    Structure A: {"a": "H1", "b": "H2"} vs Structure B: {"a=H1;b": "H2"}
	//    Under v2 length-prefixed RFC-9162 Merkle encoding, roots MUST be strictly DIFFERENT!
	rootA := ComputeCapsuleRootV2([]CapsuleBranchMeta{{
		Name: "main", Author: "x", Overlay: map[string]string{"a": "H1", "b": "H2"},
	}})
	rootB := ComputeCapsuleRootV2([]CapsuleBranchMeta{{
		Name: "main", Author: "x", Overlay: map[string]string{"a=H1;b": "H2"},
	}})
	if rootA == rootB {
		t.Fatalf("CRITICAL: delimiter collision STILL present! rootA == rootB == %s", rootA)
	}

	// 2. Zip-Slip + Windows reserved names + trailing dot/space MUST all be blocked!
	for _, bad := range []string{"../escape.txt", "/etc/passwd", "a/../../b", "C:evil.exe", "bad\\path", "null\x00byte", "CON", "dir/NUL.txt", "trail.", "space "} {
		if _, err := SanitizeCapsulePath(bad); err == nil {
			t.Fatalf("CRITICAL: malicious path %q was NOT blocked!", bad)
		}
	}

	// 3. Branch DAG cycle & missing parent MUST be rejected fail-closed!
	if err := validateBranchDAG([]CapsuleBranchMeta{
		{Name: "a", Parent: "b"},
		{Name: "b", Parent: "a"},
	}); err == nil {
		t.Fatalf("CRITICAL: branch cycle was NOT rejected!")
	}
	if err := validateBranchDAG([]CapsuleBranchMeta{
		{Name: "orphan", Parent: "nonexistent"},
	}); err == nil {
		t.Fatalf("CRITICAL: missing parent was NOT rejected!")
	}

	// 4. Signed Ed25519 v2.0 .xyz capsule export + verification + tamper rejection
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	base.Write("core/soul.go", []byte("package core // universal xyz v2"))
	base.Write("core/old.key", []byte("to-be-forgotten"))

	winA := base.ForkZeroCopy("window-A", "agent-A")
	winA.Write("mod/heal.go", []byte("package mod // healing v2"))
	winA.DeleteWhiteout("core/old.key")

	winB := base.ForkZeroCopy("window-B", "agent-B")
	winB.Write("mod/sync.go", []byte("package mod // sync v2"))

	exported, err := ExportSignedCoWToCapsule(xyzPath, []*CoWLayer{base, winA, winB}, store, priv)
	if err != nil {
		t.Fatalf("export signed .xyz: %v", err)
	}
	imported, _, _, err := ImportAndVerifyCapsule(xyzPath)
	if err != nil || imported.RootMerkleHex != exported.RootMerkleHex || imported.SigHex == "" {
		t.Fatalf("import signed .xyz failed: err=%v", err)
	}

	// 5. Branch + Non-author Merge + Unpack on disk
	if _, err := BranchCapsuleFile(xyzPath, "main", "window-C", "agent-C"); err != nil {
		t.Fatalf("branch .xyz: %v", err)
	}
	if _, _, err := MergeCapsuleFile(xyzPath, "main", "window-A", "window-B", "agent-A"); err == nil {
		t.Fatalf("CRITICAL: author self-merge was allowed!")
	}
	res, mergedCap, err := MergeCapsuleFile(xyzPath, "main", "window-A", "window-B", "independent-judge")
	if err != nil || !res.Merged {
		t.Fatalf("merge .xyz failed: res=%+v err=%v", res, err)
	}
	outDir := filepath.Join(dir, "unpacked")
	nFiles, err := UnpackCapsuleBranch(xyzPath, "main", outDir)
	if err != nil || nFiles != 3 {
		t.Fatalf("unpack .xyz: nFiles=%d err=%v", nFiles, err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "core", "old.key")); !os.IsNotExist(err) {
		t.Fatalf("CRITICAL: whiteout file materialized on unpack!")
	}

	// 6. 1-bit tamper in compressed .xyz -> MUST reject BEFORE gunzip!
	raw, _ := os.ReadFile(xyzPath)
	raw[len(raw)-3] ^= 0x01
	tampered := filepath.Join(dir, "tampered.xyz")
	_ = os.WriteFile(tampered, raw, 0o644)
	if _, _, _, err := ImportAndVerifyCapsule(tampered); err == nil {
		t.Fatalf("CRITICAL: 1-bit tampered .xyz was NOT rejected!")
	}

	// 7. Wire sync check
	serverTrie, clientTrie := NewFastMerkleTrie(), NewFastMerkleTrie()
	payload := []byte("portable-cross-device-memory-payload")
	for i := 0; i < 1000; i++ {
		k := fmt.Sprintf("mem_%05d", i)
		serverTrie.Put(k, payload)
		clientTrie.Put(k, payload)
	}
	serverTrie.Put("brand_new_mac_memory", payload)
	cConn, sConn := net.Pipe()
	errCh := make(chan error, 1)
	go func() {
		defer sConn.Close()
		errCh <- WireMerkleSyncServer(sConn, serverTrie)
	}()
	t0 := time.Now()
	_, _, err = WireMerkleSyncClient(cConn, clientTrie)
	syncDur := time.Since(t0)
	_ = cConn.Close()
	if err != nil || <-errCh != nil || clientTrie.RootHash() != serverTrie.RootHash() {
		t.Fatalf("wire sync failed")
	}

	t.Logf("UNIVERSAL .XYZ v2.0 HARDENED: collision_fix=(%s != %s) | ed25519=VERIFIED | dag_cycle=BLOCKED | win_reserved=BLOCKED | merged_root=%s | wire=%v",
		rootA[:8], rootB[:8], mergedCap.RootMerkleHex[:10], syncDur)
}
