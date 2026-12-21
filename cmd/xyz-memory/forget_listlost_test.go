package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// moveListAside takes the volume list out of the vault folder, as a restore
// that forgot one file, or a hand clean-up, would.
func moveListAside(t *testing.T, f forgetFixture) {
	t.Helper()
	if err := os.Rename(filepath.Join(f.dir, forgetVolumesFile), filepath.Join(t.TempDir(), "aside")); err != nil {
		t.Fatal(err)
	}
}

// rememberByHand saves a sentence through the CLI and returns its ID and the
// bytes of the volume now holding it (the "backup" taken before forget).
func rememberByHand(t *testing.T, f forgetFixture) (string, []string, []byte) {
	t.Helper()
	args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
	out, err := runOut(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:])
	for _, p := range f.volumes(t) {
		if raw, err := openMemory(p, f.key); err == nil && bytes.Contains(raw, []byte(id)) {
			backup, _ := os.ReadFile(p)
			return id, args, backup
		}
	}
	t.Fatal("no volume holds the note")
	return "", nil, nil
}

func putBack(t *testing.T, f forgetFixture, backup []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze"), backup, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertNoteStaysHidden(t *testing.T, f forgetFixture, why string) {
	t.Helper()
	if res, err := searchVaultDir(f.dir, f.key, "note to forget", "", 50); err != nil || len(res.Matches) != 0 {
		t.Fatalf("%s: search brings the note back: %+v %v", why, res.Matches, err)
	}
	if strings.Contains(mcpSearchText(t, f, "note to forget"), "note to forget") {
		t.Fatalf("%s: mcp search hands the note to the AI", why)
	}
}

// Sealed receipts exist but the volume list is gone. That looks like receipts
// an older build left (it wrote no list), so forget still works; but a new
// receipt written now must not be listed from here on only, or a copy taken
// before it and put back later would read again. The ID stays hidden in every
// copy, and the owner is told the file is missing. 候选措辞，待 Zack 定。
func TestForgetWithMissingListHidesNewIDEverywhere(t *testing.T) {
	f := newForgetFixture(t)
	backup, err := os.ReadFile(f.volumes(t)[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err != nil {
		t.Fatal(err)
	}
	moveListAside(t, f)
	var out bytes.Buffer
	warn := captureWarn(t)
	id := f.rows[2]["id"]
	if err := run([]string{"forget", id, "--yes", "--key", f.keyPath, "--dir", f.dir}, nil, &out, false, false); err != nil {
		t.Fatalf("forget must go on without the list: %v", err)
	}
	putBack(t, f, backup)
	if res, err := searchVaultDir(f.dir, f.key, "a quiet morning", "", 50); err != nil || len(res.Matches) != 0 {
		t.Fatalf("the forgotten record read again from a copy put back: %+v %v", res.Matches, err)
	}
	if !strings.Contains(warn.String(), forgetVolumesFile) {
		t.Fatalf("the owner is not told the list is missing: %q", warn.String())
	}
}

// The list is unreadable and the last receipt was taken back by a hand
// remember, so no receipts file is left. Reading says the list is damaged.
// Forget does not dead-end: with no receipt there is nothing the old list
// protected, so it starts a new list and hides this ID in every copy; a copy
// taken before the first forget stays hidden after the second.
// 候选措辞，待 Zack 定。
func TestForgetDamagedListWithNoReceiptsGoesOn(t *testing.T) {
	f := newForgetFixture(t)
	id, args, backup := rememberByHand(t, f)
	if _, err := forgetRecord(f.dir, f.key, id); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.dir, forgetVolumesFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runOut(t, args...); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(f.dir, forgetReceiptFile)); !os.IsNotExist(err) {
		t.Fatalf("the last receipt should be gone: %v", err)
	}
	warn := captureWarn(t)
	statsCLI(t, f)
	stats := dispatchMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, "xyz_memory_stats", "", "", 0, "", "", "")
	for name, text := range map[string]string{"cli": warn.String(), "mcp": fmt.Sprint(stats.Result)} {
		if !strings.Contains(text, forgetVolumesFile) {
			t.Fatalf("%s says nothing about the damaged list: %q", name, text)
		}
	}
	warn.Reset()
	if p, err := runOut(t, "forget", id, "--key", f.keyPath, "--dir", f.dir); err != nil && !strings.Contains(p, "id=") {
		t.Fatalf("the preview must not dead-end: %q %v", p, err)
	}
	var out bytes.Buffer
	if err := run([]string{"forget", id, "--yes", "--key", f.keyPath, "--dir", f.dir}, nil, &out, false, false); err != nil {
		t.Fatalf("forget must go on, naming the file: %v", err)
	}
	if !strings.Contains(warn.String(), forgetVolumesFile) {
		t.Fatalf("the owner is not told the list was replaced: %q", warn.String())
	}
	putBack(t, f, backup)
	assertNoteStaysHidden(t, f, "copy taken before the first forget")
}
