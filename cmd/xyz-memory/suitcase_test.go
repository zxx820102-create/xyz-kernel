package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSuitcasePackRestoreWithReceiptsAndNoKeyLeak(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src-vault")
	dstDir := filepath.Join(root, "dst-vault")
	outZip := filepath.Join(root, "move.zip")
	_ = os.MkdirAll(srcDir, 0o700)

	var key [32]byte
	_, _ = rand.Read(key[:])
	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "搬家记忆一")
	r2 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p2", "note", "搬家记忆二")
	if _, err := ingestRecords(srcDir, key, []record{r1}, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(srcDir, key, []record{r2}, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	// Real forget receipt sibling file (R12).
	if err := os.WriteFile(filepath.Join(srcDir, "forget-receipts.xyze"), []byte("receipt-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	resPack, err := packSuitcase(srcDir, key, outZip)
	if err != nil {
		t.Fatalf("packSuitcase failed: %v", err)
	}
	if resPack.Volumes != 2 || resPack.Receipts != 1 || resPack.TotalRecords != 2 || !strings.Contains(resPack.NextStep, "suitcase restore") {
		t.Fatalf("unexpected pack result: %+v", resPack)
	}

	// M8: byte-for-byte check that NO zip entry contains the key bytes or hex key.
	zr, err := zip.OpenReader(outZip)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		if containsKeyMaterial(buf.Bytes(), key) {
			t.Fatalf("key material leaked in zip entry %s", f.Name)
		}
	}
	_ = zr.Close()

	// Restore into clean destination directory.
	resRest, err := restoreSuitcase(outZip, key, dstDir)
	if err != nil {
		t.Fatalf("restoreSuitcase failed: %v", err)
	}
	if resRest.Volumes != 2 || resRest.Receipts != 1 || resRest.TotalRecords != 2 {
		t.Fatalf("unexpected restore result: %+v", resRest)
	}
	st, err := vaultStatsDir(dstDir, key)
	if err != nil || st.Volumes != 2 || st.Total != 2 {
		t.Fatalf("restored vault stats mismatch: vols=%d total=%d err=%v", st.Volumes, st.Total, err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "forget-receipts.xyze")); err != nil {
		t.Fatalf("forget-receipts.xyze was not restored: %v", err)
	}

	// M2: restoring into non-empty destination MUST be refused.
	if _, err := restoreSuitcase(outZip, key, dstDir); err == nil {
		t.Fatalf("expected error restoring into non-empty destination")
	}
}

func TestSuitcaseFailurePreservesExistingOutAndEmptyDest(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	_ = os.MkdirAll(srcDir, 0o700)
	var key, wrongKey [32]byte
	_, _ = rand.Read(key[:])
	_, _ = rand.Read(wrongKey[:])

	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "a", "note", "卷一")
	r2 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "b", "note", "卷二")
	_, _ = ingestRecords(srcDir, key, []record{r1}, maxRecords, true)
	_, _ = ingestRecords(srcDir, key, []record{r2}, maxRecords, true)

	// R22: existing --out must NOT be overwritten or damaged.
	existingOut := filepath.Join(root, "keep.zip")
	if err := os.WriteFile(existingOut, []byte("precious-existing-suitcase"), 0o600); err != nil {
		t.Fatal(err)
	}
	origSum := sha256.Sum256([]byte("precious-existing-suitcase"))
	if _, err := packSuitcase(srcDir, key, existingOut); err == nil {
		t.Fatalf("expected error when --out already exists")
	}
	afterBytes, _ := os.ReadFile(existingOut)
	if sha256.Sum256(afterBytes) != origSum {
		t.Fatalf("existing --out was modified on pack refusal!")
	}

	// Pack a valid suitcase, then test wrong-key restore leaves dst untouched (R22).
	goodZip := filepath.Join(root, "good.zip")
	if _, err := packSuitcase(srcDir, key, goodZip); err != nil {
		t.Fatal(err)
	}
	dstWrong := filepath.Join(root, "dst-wrong")
	_ = os.MkdirAll(dstWrong, 0o700)
	if _, err := restoreSuitcase(goodZip, wrongKey, dstWrong); err == nil {
		t.Fatalf("expected error restoring with wrong key")
	}
	if entries, _ := os.ReadDir(dstWrong); len(entries) != 0 {
		t.Fatalf("wrong-key restore left partial files behind: %v", entries)
	}

	// M3: tampered SHA-256 in manifest must reject & leave dst untouched.
	badSHAZip := filepath.Join(root, "bad-sha.zip")
	mutateZipManifest(t, goodZip, badSHAZip, func(m *suitcaseManifest) { m.Volumes[1].SHA256 = strings.Repeat("0", 64) })
	dstSHA := filepath.Join(root, "dst-sha")
	_ = os.MkdirAll(dstSHA, 0o700)
	if _, err := restoreSuitcase(badSHAZip, key, dstSHA); err == nil {
		t.Fatalf("expected error on tampered manifest sha256")
	}
	if entries, _ := os.ReadDir(dstSHA); len(entries) != 0 {
		t.Fatalf("tampered sha restore left partial files behind: %v", entries)
	}

	// M7: tampered record count in manifest must reject.
	badCountZip := filepath.Join(root, "bad-count.zip")
	mutateZipManifest(t, goodZip, badCountZip, func(m *suitcaseManifest) { m.Volumes[0].Records = 99; m.TotalRecords = 100 })
	if _, err := restoreSuitcase(badCountZip, key, filepath.Join(root, "dst-cnt")); err == nil {
		t.Fatalf("expected error on tampered record count")
	}

	// M1, M6, M12, M14: single-violation suitcases that STILL carry a valid manifest.json (anti-R60)!
	addExtraZipEntry := func(srcZip, dstZip, entryName string, payload []byte) {
		zr, _ := zip.OpenReader(srcZip)
		defer zr.Close()
		out, _ := os.Create(dstZip)
		zw := zip.NewWriter(out)
		for _, f := range zr.File {
			rc, _ := f.Open()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			_ = rc.Close()
			w, _ := zw.Create(f.Name)
			_, _ = w.Write(buf.Bytes())
		}
		w, _ := zw.Create(entryName)
		_, _ = w.Write(payload)
		_ = zw.Close()
		_ = out.Close()
	}

	// M1: valid suitcase + extra .key file -> must reject.
	zipM1 := filepath.Join(root, "m1.zip")
	addExtraZipEntry(goodZip, zipM1, "vault/extra.key", []byte("not-key-bytes"))
	if _, err := restoreSuitcase(zipM1, key, filepath.Join(root, "dst-m1")); err == nil {
		t.Fatalf("M1: expected rejection for .key entry inside valid suitcase")
	}

	// M6: valid suitcase + path traversal entry -> must reject.
	zipM6 := filepath.Join(root, "m6.zip")
	addExtraZipEntry(goodZip, zipM6, "../escape.xyze", []byte("x"))
	if _, err := restoreSuitcase(zipM6, key, filepath.Join(root, "dst-m6")); err == nil {
		t.Fatalf("M6: expected rejection for path traversal entry inside valid suitcase")
	}

	// M12: valid suitcase + renamed file containing raw key bytes -> must reject on restore!
	zipM12 := filepath.Join(root, "m12.zip")
	addExtraZipEntry(goodZip, zipM12, "vault/disguised.bin", key[:])
	if _, err := restoreSuitcase(zipM12, key, filepath.Join(root, "dst-m12")); err == nil {
		t.Fatalf("M12: expected rejection for hidden key bytes on restore")
	}

	// Duplicate volume name in manifest must be rejected before renaming (R22).
	zipDup := filepath.Join(root, "dup.zip")
	mutateZipManifest(t, goodZip, zipDup, func(m *suitcaseManifest) {
		m.Volumes = append(m.Volumes, m.Volumes[0])
		m.TotalRecords += m.Volumes[0].Records
	})
	dstDup := filepath.Join(root, "dst-dup")
	_ = os.MkdirAll(dstDup, 0o700)
	if _, err := restoreSuitcase(zipDup, key, dstDup); err == nil || !strings.Contains(err.Error(), "invalid or duplicate volume name") {
		t.Fatalf("M18b: expected manifest duplicate volume name error, got %v", err)
	}
	if entries, _ := os.ReadDir(dstDup); len(entries) != 0 {
		t.Fatalf("duplicate manifest left partial files: %v", entries)
	}
}

func TestSuitcasePendingForgetLegacyReceiptAndTwoSharesCLIRestore(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	_ = os.MkdirAll(srcDir, 0o700)
	keyPath := filepath.Join(root, "owner.key")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "新电脑两张卡恢复实测")
	if _, err := ingestRecords(srcDir, key, []record{r1}, maxRecords, true); err != nil {
		t.Fatal(err)
	}

	// Unfinished forget (.xyz-forget) MUST block pack.
	pending := filepath.Join(srcDir, ".xyz-forget")
	_ = os.MkdirAll(pending, 0o700)
	if _, err := packSuitcase(srcDir, key, filepath.Join(root, "blocked.zip")); err == nil {
		t.Fatalf("expected pack refusal when .xyz-forget exists")
	}
	_ = os.RemoveAll(pending)

	// Legacy forget-receipts.jsonl MUST be packed and restored alongside volumes.
	if err := os.WriteFile(filepath.Join(srcDir, "forget-receipts.jsonl"), []byte(`{"id":"abc"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Full CLI pack + CLI restore using ONLY suitcase + 2 shares (--s1 --s2) on a new machine!
	zipPath := filepath.Join(root, "cli-move.zip")
	var outPack bytes.Buffer
	if err := run([]string{"suitcase", "pack", "--key", keyPath, "--dir", srcDir, "--out", zipPath}, strings.NewReader(""), &outPack, false, false); err != nil {
		t.Fatalf("CLI suitcase pack failed: %v", err)
	}
	shares, err := splitKey2Of3(key)
	if err != nil {
		t.Fatal(err)
	}
	newDir := filepath.Join(root, "new-machine-vault")
	newKeyPath := filepath.Join(root, "new-owner.key")
	var outRest bytes.Buffer
	if err := run([]string{"suitcase", "restore", "--in", zipPath, "--dir", newDir, "--s1", shares[0], "--s2", shares[2], "--key", newKeyPath}, strings.NewReader(""), &outRest, false, false); err != nil {
		t.Fatalf("CLI suitcase restore with 2 shares failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "forget-receipts.jsonl")); err != nil {
		t.Fatalf("legacy forget-receipts.jsonl missing after restore: %v", err)
	}
	recKey, err := loadKey(newKeyPath)
	if err != nil || recKey != key {
		t.Fatalf("recovered key mismatch: err=%v", err)
	}
	st, err := vaultStatsDir(newDir, recKey)
	if err != nil || st.Total != 1 {
		t.Fatalf("new-machine vault stats mismatch: total=%d err=%v", st.Total, err)
	}

	// R56: help suitcase works cleanly.
	var outHelp bytes.Buffer
	if err := run([]string{"help", "suitcase"}, strings.NewReader(""), &outHelp, false, false); err != nil {
		t.Fatalf("help suitcase failed: %v", err)
	}
	if !strings.Contains(outHelp.String(), "suitcase pack") || !strings.Contains(outHelp.String(), "suitcase restore") {
		t.Fatalf("unexpected help suitcase output: %q", outHelp.String())
	}
	// Bad args return usage error cleanly.
	if _, err := parseSuitcase([]string{"bad"}); err == nil {
		t.Fatalf("expected usage error on invalid suitcase subcommand")
	}
}

func TestSuitcaseUnreadableReceiptAndMutationGuards(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	_ = os.MkdirAll(srcDir, 0o700)
	keyPath := filepath.Join(root, "owner.key")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	// Create 2 distinct volumes with different record counts (1 vs 2) for M7 & M16.
	r1 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p1", "note", "第一卷一条")
	if _, err := ingestRecords(srcDir, key, []record{r1}, 1, true); err != nil {
		t.Fatal(err)
	}
	r2 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p2", "note", "第二卷第一条")
	r3 := makeRecord("text", hex.EncodeToString(make([]byte, 32)), "p3", "note", "第二卷第二条")
	if _, err := ingestRecords(srcDir, key, []record{r2, r3}, 2, true); err != nil {
		t.Fatal(err)
	}

	// R62: unreadable receipt (directory at forget-receipts.xyze works on Windows too) MUST refuse pack.
	badRcDir := filepath.Join(srcDir, "forget-receipts.xyze")
	_ = os.MkdirAll(badRcDir, 0o700)
	r62Out := filepath.Join(root, "r62.zip")
	if _, err := packSuitcase(srcDir, key, r62Out); err == nil {
		t.Fatalf("R62: expected pack refusal when forget-receipts.xyze is unreadable")
	}
	if _, err := os.Stat(r62Out); !os.IsNotExist(err) {
		t.Fatalf("R62: pack created output zip despite unreadable receipt")
	}
	_ = os.RemoveAll(badRcDir)

	// M22: key bytes hidden inside receipt MUST be rejected at pack time.
	rcPath := filepath.Join(srcDir, "forget-receipts.jsonl")
	_ = os.WriteFile(rcPath, key[:], 0o600)
	if _, err := packSuitcase(srcDir, key, filepath.Join(root, "m22.zip")); err == nil {
		t.Fatalf("M22: expected pack refusal when receipt contains key bytes")
	}
	_ = os.WriteFile(rcPath, []byte(`{"id":"r1"}`+"\n"), 0o600)

	// M15: pre-existing <out>.tmp proves pack writes to .tmp atomically (never directly to --out).
	m15Out := filepath.Join(root, "m15.zip")
	_ = os.WriteFile(m15Out+".tmp", []byte("in-flight"), 0o600)
	if _, err := packSuitcase(srcDir, key, m15Out); err == nil {
		t.Fatalf("M15: expected pack failure when <out>.tmp already exists")
	}
	if _, err := os.Stat(m15Out); !os.IsNotExist(err) {
		t.Fatalf("M15: direct write to --out bypassed atomic .tmp")
	}

	// Valid 2-volume + receipt suitcase for restore mutation tests.
	goodZip := filepath.Join(root, "good2.zip")
	if _, err := packSuitcase(srcDir, key, goodZip); err != nil {
		t.Fatalf("pack 2-vol failed: %v", err)
	}

	// M7: swap per-volume record counts while keeping TotalRecords identical -> must fail.
	zipM7 := filepath.Join(root, "m7.zip")
	mutateZipManifest(t, goodZip, zipM7, func(m *suitcaseManifest) {
		m.Volumes[0].Records, m.Volumes[1].Records = m.Volumes[1].Records, m.Volumes[0].Records
	})
	if _, err := restoreSuitcase(zipM7, key, filepath.Join(root, "dst-m7")); err == nil {
		t.Fatalf("M7: expected per-volume record count mismatch failure")
	}

	// M9d: receipt sha256 mismatch -> must fail.
	zipM9d := filepath.Join(root, "m9d.zip")
	mutateZipManifest(t, goodZip, zipM9d, func(m *suitcaseManifest) {
		m.Receipts[0].SHA256 = strings.Repeat("0", 64)
	})
	if _, err := restoreSuitcase(zipM9d, key, filepath.Join(root, "dst-m9d")); err == nil {
		t.Fatalf("M9d: expected receipt sha256 mismatch failure")
	}

	// M18: unrecognized volume name (not vol-*.xyze) -> must fail manifest validation.
	zipM18v := filepath.Join(root, "m18v.zip")
	mutateZipManifest(t, goodZip, zipM18v, func(m *suitcaseManifest) {
		m.Volumes[0].Name = "notes.xyze"
	})
	if _, err := restoreSuitcase(zipM18v, key, filepath.Join(root, "dst-m18v")); err == nil || !strings.Contains(err.Error(), "invalid or duplicate volume name") {
		t.Fatalf("M18: expected invalid volume name rejection, got %v", err)
	}

	// M18c: unrecognized receipt name -> must fail manifest validation.
	zipM18r := filepath.Join(root, "m18r.zip")
	mutateZipManifest(t, goodZip, zipM18r, func(m *suitcaseManifest) {
		m.Receipts[0].Name = "evil-receipt.txt"
	})
	if _, err := restoreSuitcase(zipM18r, key, filepath.Join(root, "dst-m18r")); err == nil || !strings.Contains(err.Error(), "invalid or duplicate receipt name") {
		t.Fatalf("M18c: expected invalid receipt name rejection, got %v", err)
	}

	// M16: manifest valid, 2nd rename fails -> rollback leaves destination empty.
	dstM16 := filepath.Join(root, "dst-m16")
	origRename := suitcaseRenameFn
	calls := 0
	suitcaseRenameFn = func(oldpath, newpath string) error {
		calls++
		if calls == 2 {
			return errors.New("injected rename failure")
		}
		return os.Rename(oldpath, newpath)
	}
	_, m16Err := restoreSuitcase(goodZip, key, dstM16)
	suitcaseRenameFn = origRename
	if m16Err == nil {
		t.Fatalf("M16: expected error on injected rename failure")
	}
	if entries, _ := os.ReadDir(dstM16); len(entries) != 0 {
		t.Fatalf("M16: rollback failed, destination not empty: %v", entries)
	}

	// M19 & M20: two-card restore refuses existing --key (bytes intact) and does not write --key on failure.
	shares, err := splitKey2Of3(key)
	if err != nil {
		t.Fatal(err)
	}
	existingKey := filepath.Join(root, "existing.key")
	sentinel := []byte("do-not-overwrite-sentinel")
	_ = os.WriteFile(existingKey, sentinel, 0o600)
	var outBuf bytes.Buffer
	if err := run([]string{"suitcase", "restore", "--in", goodZip, "--dir", filepath.Join(root, "dst-m19"), "--s1", shares[0], "--s2", shares[1], "--key", existingKey}, strings.NewReader(""), &outBuf, false, false); err == nil {
		t.Fatalf("M19: expected refusal when --key already exists")
	}
	if got, _ := os.ReadFile(existingKey); !bytes.Equal(got, sentinel) {
		t.Fatalf("M19: existing --key was modified")
	}

	corruptZip := filepath.Join(root, "corrupt-m20.zip")
	rawZip, _ := os.ReadFile(goodZip)
	rawZip[len(rawZip)/2] ^= 0xff
	_ = os.WriteFile(corruptZip, rawZip, 0o600)
	m20Key := filepath.Join(root, "m20-should-not-exist.key")
	if err := run([]string{"suitcase", "restore", "--in", corruptZip, "--dir", filepath.Join(root, "dst-m20"), "--s1", shares[0], "--s2", shares[1], "--key", m20Key}, strings.NewReader(""), &outBuf, false, false); err == nil {
		t.Fatalf("M20: expected error restoring corrupt suitcase")
	}
	if _, err := os.Stat(m20Key); !os.IsNotExist(err) {
		t.Fatalf("M20: failed two-card restore must not create --key file")
	}
}

func mutateZipManifest(t *testing.T, srcZip, dstZip string, edit func(*suitcaseManifest)) {
	t.Helper()
	zr, err := zip.OpenReader(srcZip)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out, err := os.Create(dstZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		data := buf.Bytes()
		if f.Name == "manifest.json" {
			var m suitcaseManifest
			_ = json.Unmarshal(data, &m)
			edit(&m)
			data, _ = json.Marshal(m)
		}
		w, _ := zw.Create(f.Name)
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	_ = out.Close()
}
