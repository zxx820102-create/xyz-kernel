package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func dirDigestMap(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.IsDir() || e.Name() == ".xyz-forget.lock" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		out[e.Name()] = hex.EncodeToString(sum[:])
	}
	return out
}

func assertSameDirDigests(t *testing.T, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("vault dir file count changed: before=%v after=%v", before, after)
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("vault file %s changed: before=%s after=%s", k, v, after[k])
		}
	}
}

func TestCompactVaultRealVolumesEnrichedAndDryRun(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	archive := filepath.Join(root, "archive")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}

	// Build 3 real product volumes using ingestRecords, including an enriched same-ID record.
	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "第一条真实记录")
	r2 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p2", "note", "第二条真实记录")
	r1Enriched := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "第一条真实记录")
	r1Enriched["time"] = "2026-12-21T10:00:00Z"

	for _, batch := range [][]record{{r1}, {r2}, {r1Enriched}} {
		if _, err := ingestRecords(dir, key, batch, maxRecords, true); err != nil {
			t.Fatal(err)
		}
	}
	// Place a real forget-receipts.xyze sibling file to verify R12 compatibility.
	if err := os.WriteFile(filepath.Join(dir, "forget-receipts.xyze"), []byte("sibling"), 0o600); err != nil {
		t.Fatal(err)
	}

	beforeDry := dirDigestMap(t, dir)
	dry, err := compactVaultDir(dir, key, archive, false, maxRecords)
	if err != nil {
		t.Fatalf("dry-run failed: %v", err)
	}
	if dry.Applied || dry.VolumesBefore != 3 || dry.RecordsAfter != 2 {
		t.Fatalf("unexpected dry-run report: %+v", dry)
	}
	assertSameDirDigests(t, beforeDry, dirDigestMap(t, dir))

	// Apply compaction: 3 volumes -> 1 volume, 2 merged records, 3 originals archived.
	rep, err := compactVaultDir(dir, key, archive, true, maxRecords)
	if err != nil {
		t.Fatalf("apply compact failed: %v", err)
	}
	if !rep.Applied || rep.VolumesBefore != 3 || rep.VolumesAfter != 1 || rep.RecordsAfter != 2 || len(rep.ArchivedFiles) != 3 {
		t.Fatalf("unexpected apply report: %+v", rep)
	}
	st, err := vaultStatsDir(dir, key)
	if err != nil || st.Volumes != 1 || st.Total != 2 {
		t.Fatalf("stats after compact mismatch: vols=%d total=%d err=%v", st.Volumes, st.Total, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "forget-receipts.xyze")); err != nil {
		t.Fatalf("forget-receipts.xyze must stay untouched: %v", err)
	}
	for _, f := range rep.ArchivedFiles {
		if _, err := os.Stat(filepath.Join(archive, f)); err != nil {
			t.Fatalf("archived original missing: %s", f)
		}
	}
}

func TestCompactVaultArchiveCollisionLeavesVaultUntouched(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	archive := filepath.Join(root, "archive")
	_ = os.MkdirAll(dir, 0o700)
	_ = os.MkdirAll(archive, 0o700)
	var key [32]byte
	_, _ = rand.Read(key[:])

	for i, txt := range []string{"卷一", "卷二", "卷三"} {
		r := makeRecord("text", hex.EncodeToString(make([]byte, 32)), string(rune('a'+i)), "note", txt)
		if _, err := ingestRecords(dir, key, []record{r}, maxRecords, true); err != nil {
			t.Fatal(err)
		}
	}
	vols, _ := listVaultVolumes(dir)
	// Pre-plant a collision on the SECOND volume in archiveDir (R22).
	if err := os.WriteFile(filepath.Join(archive, filepath.Base(vols[1])), []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}

	before := dirDigestMap(t, dir)
	if _, err := compactVaultDir(dir, key, archive, true, maxRecords); err == nil {
		t.Fatalf("expected error on archive target collision")
	}
	// Every single file in vault dir MUST be byte-for-byte unchanged!
	assertSameDirDigests(t, before, dirDigestMap(t, dir))
}

func TestCompactVaultRejectsCorruptSourceAndUnrecognizedXYZE(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	archive := filepath.Join(root, "archive")
	_ = os.MkdirAll(dir, 0o700)
	var key [32]byte
	_, _ = rand.Read(key[:])

	// R23: non-standard .xyze with 0 vol-*.xyze must return error, never silent 0.
	if err := os.WriteFile(filepath.Join(dir, "legacy-backup.xyze"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compactVaultDir(dir, key, archive, false, maxRecords); err == nil {
		t.Fatalf("expected error when only unrecognized .xyze exists")
	}
	_ = os.Remove(filepath.Join(dir, "legacy-backup.xyze"))

	// Corrupt 1 byte in one of 2 volumes: must fail and leave vault untouched.
	for i, txt := range []string{"好卷一", "坏卷二"} {
		r := makeRecord("text", hex.EncodeToString(make([]byte, 32)), string(rune('x'+i)), "note", txt)
		_, _ = ingestRecords(dir, key, []record{r}, maxRecords, true)
	}
	vols, _ := listVaultVolumes(dir)
	raw, _ := os.ReadFile(vols[1])
	raw[len(raw)-4] ^= 0xFF
	_ = os.WriteFile(vols[1], raw, 0o600)

	before := dirDigestMap(t, dir)
	if _, err := compactVaultDir(dir, key, archive, true, maxRecords); err == nil {
		t.Fatalf("expected error on corrupt source volume")
	}
	assertSameDirDigests(t, before, dirDigestMap(t, dir))
}
