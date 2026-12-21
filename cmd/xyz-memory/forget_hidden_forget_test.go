package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// forget of an ID whose only copy is a hidden one in an old volume previews
// it, warns before it asks to confirm, and clears the copy on --yes without a
// second receipt row.
func TestForgetClearsHiddenCopy(t *testing.T) {
	f := newForgetFixture(t)
	old := f.restoredCopy(t)
	id := f.rows[1]["id"]
	var out bytes.Buffer
	args := []string{"forget", id, "--key", f.keyPath, "--dir", f.dir}
	if err := run(args, nil, &out, false, false); !errors.Is(err, errForgetPending) {
		t.Fatalf("preview: %v", err)
	}
	for _, want := range []string{"vol-restored.xyze", "永久", "permanently", "remember", "--key " + shellQuote(f.keyPath)} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("preview lacks %q:\n%s", want, out.String())
		}
	}
	if err := run(append(args, "--yes"), nil, &bytes.Buffer{}, false, false); err != nil {
		t.Fatal(err)
	}
	raw, err := openMemory(old, f.key)
	if err != nil || bytes.Contains(raw, []byte(id)) {
		t.Fatalf("the old copy still holds it: %v", err)
	}
	rows, err := readForgetReceipts(f.dir, f.key)
	if err != nil || len(rows) != 1 {
		t.Fatalf("receipt rows = %d, want 1: %v", len(rows), err)
	}
}

// A receipt that cannot be read pauses forget and says which file and the way on.
func TestForgetWithDamagedReceiptNamesFile(t *testing.T) {
	f := newForgetFixture(t)
	f.forgetID(t, f.rows[1]["id"])
	if err := os.WriteFile(filepath.Join(f.dir, "forget-receipts.xyze"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := forgetFiles(t, f.dir)
	err := run([]string{"forget", f.rows[0]["id"], "--yes", "--key", f.keyPath, "--dir", f.dir}, nil, &bytes.Buffer{}, false, false)
	if err == nil || !strings.Contains(err.Error(), "forget-receipts.xyze") || !strings.Contains(err.Error(), "--no-receipt") {
		t.Fatalf("error: %v", err)
	}
	if len(forgetFiles(t, f.dir)) != len(before) {
		t.Fatal("a refused forget changed files")
	}
	args := []string{"forget", f.rows[0]["id"], "--yes", "--no-receipt", "--key", f.keyPath, "--dir", f.dir}
	if err := run(args, nil, &bytes.Buffer{}, false, false); err != nil {
		t.Fatalf("--no-receipt should go on: %v", err)
	}
}
