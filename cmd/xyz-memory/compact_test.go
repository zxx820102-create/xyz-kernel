package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

	// Build 3 real product volumes using ingestRecords, including an enriched same-ID record (time+title).
	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "第一条真实记录")
	r2 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p2", "note", "第二条真实记录")
	r1Enriched := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "第一条真实记录")
	r1Enriched["time"] = "2026-12-21T10:00:00Z"
	r1Enriched["title"] = "T1-Enriched"

	for _, batch := range [][]record{{r1}, {r2}, {r1Enriched}} {
		if _, err := ingestRecords(dir, key, batch, maxRecords, true); err != nil {
			t.Fatal(err)
		}
	}
	// Add a 3rd record and truly forget it via runForget so forget-receipts.xyze is genuine (M11).
	rDrop := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p3", "note", "需要忘记的秘密记录")
	if _, err := ingestRecords(dir, key, []record{rDrop}, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	var fgOut bytes.Buffer
	if err := runForget(options{command: "forget", dir: dir, id: rDrop["id"][:12], yes: true}, key, &fgOut); err != nil {
		t.Fatalf("real runForget failed: %v", err)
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

	// Apply compaction: 3 volumes -> 1 volume, 2 merged records (forgotten excluded), 3 originals archived.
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
	// M11 & M12: decrypt new compacted volume and verify forgotten ID is absent and time+title survived.
	newVolPath := filepath.Join(dir, rep.NewVolumes[0])
	plain, err := openMemory(newVolPath, key)
	if err != nil {
		t.Fatalf("open compacted volume: %v", err)
	}
	rows, err := decode(plain)
	if err != nil || len(rows) != 2 {
		t.Fatalf("decode compacted volume: len=%d err=%v", len(rows), err)
	}
	foundEnriched := false
	for _, row := range rows {
		if row["id"] == rDrop["id"] {
			t.Fatalf("forgotten record resurrected inside compacted volume!")
		}
		if row["id"] == r1["id"] {
			if row["time"] != "2026-12-21T10:00:00Z" || row["title"] != "T1-Enriched" {
				t.Fatalf("enriched time/title lost during compact: %+v", row)
			}
			foundEnriched = true
		}
	}
	if !foundEnriched {
		t.Fatalf("enriched record missing from compacted volume")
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

func TestCompactVaultMidFlightRenameFailureRollsBackAndNeverLosesRecords(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	archive := filepath.Join(root, "archive")
	_ = os.MkdirAll(dir, 0o700)
	var key [32]byte
	_, _ = rand.Read(key[:])

	for i, txt := range []string{"中断测试一", "中断测试二", "中断测试三"} {
		r := makeRecord("text", hex.EncodeToString(make([]byte, 32)), string(rune('m'+i)), "note", txt)
		if _, err := ingestRecords(dir, key, []record{r}, maxRecords, true); err != nil {
			t.Fatal(err)
		}
	}

	// 1. M2/M10/M14: Inject failure on the 3rd rename (during archiving 2nd original, after publishing new volume & archiving 1st).
	before := dirDigestMap(t, dir)
	origRename := compactRenameFn
	calls := 0
	compactRenameFn = func(oldpath, newpath string) error {
		calls++
		if calls == 3 {
			return errors.New("injected mid-archive rename failure")
		}
		return origRename(oldpath, newpath)
	}
	_, err := compactVaultDir(dir, key, archive, true, maxRecords)
	compactRenameFn = origRename
	if err == nil {
		t.Fatalf("expected mid-flight rename error")
	}
	// Vault dir MUST be byte-for-byte identical to before, with zero leftover .compact-*.tmp!
	assertSameDirDigests(t, before, dirDigestMap(t, dir))

	// 2. R54: Verify that after EVERY single rename step during a normal compact,
	// vaultStatsDir NEVER drops below 3 records (publish-before-archive invariant).
	archive2 := filepath.Join(root, "archive2")
	compactRenameFn = func(oldpath, newpath string) error {
		if rErr := origRename(oldpath, newpath); rErr != nil {
			return rErr
		}
		defaultVaultCache.invalidate(dir, key)
		st, sErr := vaultStatsDir(dir, key)
		if sErr != nil || st.Total < 3 {
			t.Errorf("R54 violation mid-compact after rename %s -> %s: total=%d err=%v", filepath.Base(oldpath), filepath.Base(newpath), st.Total, sErr)
		}
		return nil
	}
	defer func() { compactRenameFn = origRename }()
	if _, err := compactVaultDir(dir, key, archive2, true, maxRecords); err != nil {
		t.Fatalf("publish-before-archive compact failed: %v", err)
	}
}

func TestCompactHelpCommand(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"help", "compact"}, strings.NewReader(""), &out, false, false); err != nil {
		t.Fatalf("help compact returned error: %v", err)
	}
	txt := out.String()
	if !strings.Contains(txt, "compact") || !strings.Contains(txt, "--apply") || !strings.Contains(txt, "dry-run by default") {
		t.Fatalf("help compact output missing usage details: %q", txt)
	}
	// Ensure help forget is NOT polluted with compact's description.
	var fgHelp bytes.Buffer
	if err := run([]string{"help", "forget"}, strings.NewReader(""), &fgHelp, false, false); err != nil {
		t.Fatalf("help forget returned error: %v", err)
	}
	if strings.Contains(fgHelp.String(), "compact") || strings.Contains(fgHelp.String(), "merge vol-") {
		t.Fatalf("help forget polluted by compact line: %q", fgHelp.String())
	}
}

func TestCompactGuardsLockReintroducedForgottenPublishFailAndStaleTemp(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "vault")
	_ = os.MkdirAll(dir, 0o700)
	var key [32]byte
	_, _ = rand.Read(key[:])

	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "k1", "note", "保留记录一")
	r2 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "k2", "note", "稍后会被忘掉的记录二")
	_, _ = ingestRecords(dir, key, []record{r1}, maxRecords, true)
	_, _ = ingestRecords(dir, key, []record{r2}, maxRecords, true)

	// 1. M14: First rename (publish) fails -> vault dir must be byte-for-byte identical with zero .compact-*.tmp left!
	beforePubFail := dirDigestMap(t, dir)
	origRename := compactRenameFn
	compactRenameFn = func(oldpath, newpath string) error {
		return errors.New("injected publish rename failure")
	}
	_, err := compactVaultDir(dir, key, filepath.Join(root, "arc-fail"), true, maxRecords)
	compactRenameFn = origRename
	if err == nil {
		t.Fatalf("M14: expected publish failure")
	}
	assertSameDirDigests(t, beforePubFail, dirDigestMap(t, dir))

	// 2. Stale .compact-*.tmp from an interrupted run must be safely moved to archive so compact succeeds.
	stale := filepath.Join(dir, ".compact-0-deadbeef.tmp")
	if err := os.WriteFile(stale, []byte("interrupted-temp"), 0o600); err != nil {
		t.Fatal(err)
	}
	arc1 := filepath.Join(root, "arc1")
	rep1, err := compactVaultDir(dir, key, arc1, true, maxRecords)
	if err != nil {
		t.Fatalf("compact with stale temp failed: %v", err)
	}
	if !strings.Contains(rep1.Note, "上次压缩中断") {
		t.Fatalf("expected stale temp recovery note, got: %s", rep1.Note)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale temp should have been moved out of vault dir")
	}

	// 3. M11: Forget r2 AFTER first compact, then restore archived old volume containing r2, then compact again ->
	// r2 MUST NOT resurrect inside the newly compacted volume!
	var fgOut bytes.Buffer
	if err := runForget(options{command: "forget", dir: dir, id: r2["id"][:12], yes: true}, key, &fgOut); err != nil {
		t.Fatalf("runForget r2 failed: %v", err)
	}
	for _, f := range rep1.ArchivedFiles {
		if err := os.Rename(filepath.Join(arc1, f), filepath.Join(dir, f)); err != nil {
			t.Fatal(err)
		}
	}
	arc2 := filepath.Join(root, "arc2")
	rep2, err := compactVaultDir(dir, key, arc2, true, maxRecords)
	if err != nil {
		t.Fatalf("second compact after restoring old archived vol failed: %v", err)
	}
	plain, err := openMemory(filepath.Join(dir, rep2.NewVolumes[0]), key)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decode(plain)
	if err != nil || len(rows) != 1 || rows[0]["id"] != r1["id"] {
		t.Fatalf("M11: expected only r1 after re-compacting restored old volume, got %+v (err=%v)", rows, err)
	}

	// 4. M9: Holding forget lock MUST block compactVaultDir!
	lk, err := lockForget(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	if _, err := compactVaultDir(dir, key, filepath.Join(root, "arc3"), false, maxRecords); err == nil {
		t.Fatalf("M9: expected compact to fail when forget lock is already held")
	}
}
