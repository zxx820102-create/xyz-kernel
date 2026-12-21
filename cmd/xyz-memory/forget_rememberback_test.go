package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const rememberedText = "虚构的一句：窗台上的蓝色茶杯"

// remember runs the remember command on the fixture's vault and returns the
// saved ID, stdout and stderr.
func (f forgetFixture) remember(t *testing.T, text string) (id, stdout, stderr string) {
	t.Helper()
	var out bytes.Buffer
	stderr = captureStderr(t, func() {
		if err := run([]string{"remember", text, "--key", f.keyPath, "--dir", f.dir}, nil, &out, false, false); err != nil {
			t.Fatalf("remember: %v", err)
		}
	})
	m := regexp.MustCompile("id=([0-9a-f]{64})").FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("no id in %q", out.String())
	}
	return m[1], out.String(), stderr
}

func (f forgetFixture) forgetID(t *testing.T, id string) {
	t.Helper()
	args := []string{"forget", id, "--yes", "--key", f.keyPath, "--dir", f.dir}
	if err := run(args, nil, &bytes.Buffer{}, false, false); err != nil {
		t.Fatalf("forget: %v", err)
	}
}

func (f forgetFixture) readsText(t *testing.T, text string) bool {
	t.Helper()
	res, err := searchVaultDir(f.dir, f.key, text, "", 20)
	if err != nil {
		t.Fatal(err)
	}
	return len(res.Matches) > 0
}

func (f forgetFixture) receiptFound(t *testing.T, id string) bool {
	t.Helper()
	found, err := verifyForgetReceipt(f.dir, f.key, id)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// The person typing a forgotten sentence again is a new, explicit choice: it is
// saved, its receipt row is taken back, and they are told.
func TestRememberByHandBringsForgottenSentenceBack(t *testing.T) {
	f := newForgetFixture(t)
	id, _, _ := f.remember(t, rememberedText)
	f.forgetID(t, id)
	if f.readsText(t, rememberedText) {
		t.Fatal("forgotten sentence still reads")
	}
	again, out, notice := f.remember(t, rememberedText)
	if again != id || !strings.Contains(out, "已记下 1 条") {
		t.Fatalf("not saved again: %q", out)
	}
	if !strings.Contains(notice, "这句之前忘掉过，现在按你的意思重新记下") {
		t.Fatalf("no notice: %q", notice)
	}
	if !f.readsText(t, rememberedText) || f.receiptFound(t, id) {
		t.Fatal("sentence does not read, or its receipt row is still there")
	}
	if _, err := os.Lstat(filepath.Join(f.dir, "forget-receipts.xyze")); !os.IsNotExist(err) {
		t.Fatal("an empty receipt file was left behind")
	}
	// And it can be forgotten again, with a fresh receipt.
	f.forgetID(t, id)
	if f.readsText(t, rememberedText) || !f.receiptFound(t, id) {
		t.Fatal("second forget did not hide it and keep a receipt")
	}
}

// Taking back one row leaves the receipts of everything else forgotten alone.
func TestRememberByHandKeepsOtherReceipts(t *testing.T) {
	f := newForgetFixture(t)
	id, _, _ := f.remember(t, rememberedText)
	f.forgetID(t, id)
	f.forgetID(t, f.rows[0]["id"])
	f.remember(t, rememberedText)
	if !f.receiptFound(t, f.rows[0]["id"]) || f.receiptFound(t, id) {
		t.Fatal("wrong receipt rows left")
	}
}

// Receipts an older build left as a plaintext log are taken back too.
func TestRememberByHandWithLegacyReceipt(t *testing.T) {
	f := newForgetFixture(t)
	id, _, _ := f.remember(t, rememberedText)
	sum := sha256.Sum256([]byte(id))
	line := `{"id_sha256":"` + hex.EncodeToString(sum[:]) + `","time":"2026-01-11T12:12:12Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(f.dir, "forget-receipts.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if f.readsText(t, rememberedText) {
		t.Fatal("legacy receipt does not hide")
	}
	f.remember(t, rememberedText)
	if !f.readsText(t, rememberedText) {
		t.Fatal("sentence typed again by hand still hidden")
	}
}
