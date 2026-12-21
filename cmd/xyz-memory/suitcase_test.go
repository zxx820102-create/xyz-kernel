package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	if resPack.Volumes != 2 || resPack.Receipts != 1 || resPack.TotalRecords != 2 || !strings.Contains(resPack.NextStep, "key-split") {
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

	// M1 & M6: zip containing .key or path traversal must reject.
	for _, badName := range []string{"vault/owner.key", "../escape.xyze"} {
		badZip := filepath.Join(root, "bad-"+filepath.Base(badName)+".zip")
		f, _ := os.Create(badZip)
		zw := zip.NewWriter(f)
		w, _ := zw.Create(badName)
		_, _ = w.Write([]byte("bad"))
		_ = zw.Close()
		_ = f.Close()
		if _, err := restoreSuitcase(badZip, key, filepath.Join(root, "dst-bad-"+filepath.Base(badName))); err == nil {
			t.Fatalf("expected rejection for malicious entry %s", badName)
		}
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
