package kernel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUniversalWorkspaceBridgePortableAcrossOS(t *testing.T) {
	if _, err := NewLocalFSWorkspaceBridge(""); err == nil {
		t.Fatalf("expected ERR_EMPTY_WORKSPACE_ROOT")
	}
	wsDir := t.TempDir()
	truthDir := filepath.Join(wsDir, "truth")
	_ = os.MkdirAll(truthDir, 0o755)
	ackData := "2026-12-15 10:00:00\tpeer-a\t已交\tC:\\Work\\alice\\XYZ\\core.go\tabcd1234\tWindows path test\n" +
		"2026-12-15 10:05:00\tpeer-b\t已核\t/opt/workspace/xyz/core.go\tabcd1234\tUnix path test\n"
	_ = os.WriteFile(filepath.Join(truthDir, "ack.tsv"), []byte(ackData), 0o600)
	_ = os.WriteFile(filepath.Join(truthDir, "sparks.jsonl"), []byte("{\"id\":\"s1\"}\n{\"id\":\"s2\"}\n"), 0o600)

	bridge, err := NewLocalFSWorkspaceBridge(wsDir)
	if err != nil {
		t.Fatalf("NewLocalFSWorkspaceBridge: %v", err)
	}
	snap, err := bridge.InspectLiveWorkspace()
	if err != nil {
		t.Fatalf("InspectLiveWorkspace: %v", err)
	}
	if snap.AckCount != 2 || snap.SparkCount != 2 || snap.ActorCounts["peer-a"] != 1 || snap.ActorCounts["peer-b"] != 1 {
		t.Fatalf("unexpected workspace snapshot: %+v", snap)
	}
	// Verify Windows & Unix host prefixes were sanitized to portable basenames!
	for _, a := range snap.RecentAcks {
		if a.Artifact != "core.go" || strings.Contains(a.Artifact, "Work") || strings.Contains(a.Artifact, "opt") {
			t.Fatalf("host path leaked in portable snapshot: %q", a.Artifact)
		}
	}

	outXYZ := filepath.Join(t.TempDir(), "workspace-truth.xyz")
	capObj, err := bridge.ExportPortableTruthCapsule(outXYZ)
	if err != nil || capObj.BlobCount != 1 {
		t.Fatalf("ExportPortableTruthCapsule failed: err=%v blobs=%d", err, capObj.BlobCount)
	}
	verified, _, _, err := ImportAndVerifyCapsule(outXYZ)
	if err != nil || verified.RootMerkleHex != capObj.RootMerkleHex {
		t.Fatalf("re-verify portable truth capsule failed: err=%v", err)
	}
	mounts := InspectExternalMounts(map[string]string{"truth": truthDir, "missing": filepath.Join(wsDir, "none"), "empty": ""})
	if len(mounts) != 3 {
		t.Fatalf("expected 3 mount summaries, got %d", len(mounts))
	}
}
