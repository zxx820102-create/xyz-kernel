package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// restoredCopy returns the path of a byte copy of the pre-forget volume, put
// back in the vault folder after rows[1] was forgotten.
func (f forgetFixture) restoredCopy(t *testing.T) string {
	t.Helper()
	f.putBackOldCopy(t, "vol-restored.xyze", false)
	return filepath.Join(f.dir, "vol-restored.xyze")
}

// show, list, find and drop on a file in the vault folder agree with the vault.
func TestFileCommandsHideForgottenID(t *testing.T) {
	f := newForgetFixture(t)
	old := f.restoredCopy(t)
	var out bytes.Buffer
	args := []string{"list", "--key", f.keyPath, "--in", old}
	if err := run(args, nil, &out, false, true); err != nil || strings.Contains(out.String(), f.rows[1]["id"]) || !strings.Contains(out.String(), f.rows[0]["id"]) {
		t.Fatalf("list: %v %q", err, out.String())
	}
	show := []string{"show", "--key", f.keyPath, "--in", old, "--id", f.rows[1]["id"]}
	if err := run(show, nil, &out, false, true); !errors.Is(err, errUnknown) {
		t.Fatalf("show reads a forgotten record: %v", err)
	}
}

// A copy from outside the vault must not bring a forgotten record in through
// merge --out.
func TestMergeIntoVaultFolderDropsForgottenID(t *testing.T) {
	f := newForgetFixture(t)
	oldCopy, err := os.ReadFile(f.restoredCopy(t))
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	a, b := filepath.Join(outside, "a.xyze"), filepath.Join(outside, "b.xyze")
	if os.WriteFile(a, oldCopy, 0o600) != nil || os.WriteFile(b, oldCopy, 0o600) != nil {
		t.Fatal("could not write outside copies")
	}
	merged := filepath.Join(f.dir, "vol-merged.xyze")
	if err := run([]string{"merge", "--key", f.keyPath, "--in", a, "--with", b, "--out", merged}, nil, &bytes.Buffer{}, false, false); err != nil {
		t.Fatal(err)
	}
	raw, err := openMemory(merged, f.key)
	if err != nil || bytes.Contains(raw, []byte(f.rows[1]["id"])) {
		t.Fatalf("merge brought the forgotten record into the vault folder: %v", err)
	}
}
