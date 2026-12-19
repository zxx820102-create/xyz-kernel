package kernel

import (
	"path/filepath"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/gf256"
)

// TestDarkMatterTop4Elimination illuminates the remaining dark-matter functions
// (sharded_mmap_wal, reed_solomon_gf256, dialectic_sybil_guard, durable_runtime).
// DEAD4: the uds_bus and group_commit parts were retired with their (dead) code.
func TestDarkMatterTop4Elimination(t *testing.T) {
	// DARK-MATTER #2: sharded_mmap_wal.go error & empty-key guards
	if _, err := OpenShardedMmapWAL(t.TempDir(), 3); err == nil {
		t.Fatalf("expected non-pow2 shard error")
	}
	sh, err := OpenShardedMmapWAL(t.TempDir(), 4)
	if err != nil {
		t.Fatalf("open 4-shard: %v", err)
	}
	if err := sh.PutDurable("", false); err != nil {
		t.Fatalf("empty put: %v", err)
	}
	if err := sh.ForgetDurable("", false); err != nil {
		t.Fatalf("empty forget: %v", err)
	}
	_ = sh.CompactAllShards()
	_ = sh.Close()

	// DARK-MATTER #3: reed_solomon_gf256.go edge guards & gfInv(0) panic guard
	if _, _, err := RSEncodeGF256([]byte("x"), 0, 1); err == nil {
		t.Fatalf("expected bad RS params")
	}
	if _, err := RSDecodeGF256(map[int][]byte{0: {1}}, 4, 2, 4); err == nil {
		t.Fatalf("expected insufficient RS shards")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected gfInv(0) panic")
			}
		}()
		_ = gf256.Inv(0)
	}()

	// DARK-MATTER #4: dialectic_sybil_guard.go stamp bit-floor guard
	if VerifyZeroMoneyStamp(HashcashStamp{Bits: 4}, 10) {
		t.Fatalf("expected insufficient bits rejected")
	}

	// DARK-MATTER #5: durable_runtime.go LoadCheckpointFromXYZ & StepDurable error guards
	if _, _, err := StepDurable(nil, 1, RuntimePolicy{}); err == nil {
		t.Fatalf("expected nil checkpoint error")
	}
	dir := t.TempDir()
	noCPPath := filepath.Join(dir, "nocp.xyz")
	bs := NewContentBlobStore()
	base := NewBaseCoWLayer("main", bs)
	base.Write("other.txt", []byte("hi"))
	_, _ = ExportCoWToCapsule(noCPPath, []*CoWLayer{base}, bs)
	if _, err := LoadCheckpointFromXYZ(noCPPath, "missing"); err == nil {
		t.Fatalf("expected missing branch error")
	}
	if _, err := LoadCheckpointFromXYZ(noCPPath, "main"); err == nil {
		t.Fatalf("expected missing checkpoint error")
	}

	// Extra edge-branch care to push total coverage past 90%:
	if maxInt(5, 3) != 5 || maxInt(2, 9) != 9 {
		t.Fatalf("maxInt failed")
	}
	if err := unmapFileReadOnly(nil, false); err != nil {
		t.Fatalf("unmap no-op failed: %v", err)
	}
	if _, err := OpenMmapIndex(filepath.Join(dir, "does-not-exist.midx"), false); err == nil {
		t.Fatalf("expected missing mmap error")
	}
	if _, _, _, err := ImportAndVerifyCapsule(filepath.Join(dir, "missing.xyz")); err == nil {
		t.Fatalf("expected missing xyz error")
	}
	if _, err := UnpackCapsuleBranch(noCPPath, "missing-branch", filepath.Join(dir, "u")); err == nil {
		t.Fatalf("expected missing unpack branch error")
	}
	if _, err := BranchCapsuleFile(noCPPath, "missing", "b2", "a"); err == nil {
		t.Fatalf("expected missing parent branch error")
	}
	if _, _, err := MergeCapsuleFile(noCPPath, "main", "missingA", "missingB", "judge"); err == nil {
		t.Fatalf("expected missing merge branch error")
	}
}
