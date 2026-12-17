package kernel

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAtomicWriteFileReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory mode does not prevent writes here; see rename failure test")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "state")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	blockCareWrites(t, dir)
	if err := atomicWriteFile(path, []byte("new"), 0600); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission error, got %v", err)
	}
	if string(readCareFile(t, path)) != "old" {
		t.Fatal("failed write changed existing file")
	}
	if node, err := OpenP2PCareNode(dir, "a"); node != nil || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("started without a durable key: %v", err)
	}
}

func TestAtomicWriteFileReplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	// Keep a hard link to prove an in-place write would change the old bytes.
	alias := filepath.Join(dir, "old")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWriteFile(path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(path)
	if err != nil || string(readCareFile(t, alias)) != "old" || string(readCareFile(t, path)) != "new" {
		t.Fatalf("expected complete replacement: %v", err)
	}
	if runtime.GOOS != "windows" && current.Mode().Perm() != 0600 {
		t.Fatal(current.Mode())
	}
}

func TestAtomicWriteFileRenameFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "taken")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := atomicWriteFile(target, []byte("new"), 0600); err == nil {
		t.Fatal("rename over directory succeeded")
	}
	items, err := os.ReadDir(dir)
	if err != nil || len(items) != 1 || !items[0].IsDir() {
		t.Fatalf("destination changed or temporary file leaked: %v %v", items, err)
	}
}

func TestCareQuarantineFailureKeepsOriginal(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory mode does not prevent renames here")
	}
	dir := t.TempDir()
	if _, err := OpenP2PCareNode(dir, "a"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "care_node_state.json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	blockCareWrites(t, dir)
	node, err := OpenP2PCareNode(dir, "a")
	if node != nil || !errors.Is(err, ErrStateCorrupt) || !errors.Is(err, os.ErrPermission) || string(readCareFile(t, path)) != "{" {
		t.Fatalf("expected both corruption and rename errors, got %v", err)
	}
}

func TestAtomicWriteFileReportsDirectoryOpenFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX directory permissions")
	}
	// Write and search allow replacement, but opening the directory for
	// syncing needs read permission. Never report durable success here.
	dir := t.TempDir()
	path := filepath.Join(dir, "state")
	if err := os.Chmod(dir, 0300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	err := atomicWriteFile(path, []byte("visible"), 0600)
	if !errors.Is(err, os.ErrPermission) || string(readCareFile(t, path)) != "visible" {
		t.Fatalf("expected a visible replacement and directory open error: %v", err)
	}
}
