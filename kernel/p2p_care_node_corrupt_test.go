package kernel

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func readCareFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func requireCorruptState(t *testing.T, dir string, damaged []byte) {
	t.Helper()
	path := filepath.Join(dir, "care_node_state.json")
	if err := os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if node, err := OpenP2PCareNode(dir, "a"); node != nil || !errors.Is(err, ErrStateCorrupt) {
		t.Fatalf("damaged state returned node=%t, err=%v", node != nil, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("damaged state still in place: %v", err)
	}
	files, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(files) != 1 || !bytes.Equal(readCareFile(t, files[0]), damaged) {
		t.Fatalf("expected one byte-identical quarantine file: %v, %v", files, err)
	}
}

func TestCareP1TruncatedState(t *testing.T) {
	dir := t.TempDir()
	node, err := OpenP2PCareNode(dir, "a")
	if err != nil {
		t.Fatal(err)
	}
	for _, wish := range []string{"wish-A", "wish-B", "wish-C", "wish-D", "wish-E"} {
		if _, err := node.PostWish("a", wish); err != nil {
			t.Fatal(err)
		}
	}
	raw := readCareFile(t, filepath.Join(dir, "care_node_state.json"))
	if bytes.Count(raw, []byte("wish-")) != 5 {
		t.Fatal("expected five persisted wishes before truncation")
	}
	requireCorruptState(t, dir, raw[:len(raw)/2])
}

func TestCareStateRequiresWishes(t *testing.T) {
	for _, raw := range []string{"{}", "null", `{"wishes":null}`} {
		t.Run(raw, func(t *testing.T) { requireCorruptState(t, t.TempDir(), []byte(raw)) })
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "care_node_state.json"), []byte(`{"wishes":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	node, err := OpenP2PCareNode(dir, "a")
	if err != nil || node.state.TimebankCredits == nil {
		t.Fatalf("valid empty state rejected or unusable: %v", err)
	}
}

func TestCareP2TruncatedIdentity(t *testing.T) {
	dir := t.TempDir()
	if _, err := OpenP2PCareNode(dir, "a"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "node_identity.key")
	damaged := readCareFile(t, path)[:40]
	if err := os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if node, err := OpenP2PCareNode(dir, "a"); node != nil || !errors.Is(err, ErrIdentityCorrupt) {
		t.Fatalf("damaged identity returned node=%t, err=%v", node != nil, err)
	}
	if !bytes.Equal(readCareFile(t, path), damaged) {
		t.Fatal("identity replaced")
	}
}

func TestCareP2bFirstIdentity(t *testing.T) {
	dir := t.TempDir()
	first, err := OpenP2PCareNode(dir, "a")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "node_identity.key")
	info, err := os.Stat(path)
	if err != nil || info.Size() != 64 || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("expected 64-byte private key, mode 0600: %v %v", info, err)
	}
	again, err := OpenP2PCareNode(dir, "a")
	if err != nil || first.state.NodeID != again.state.NodeID || !bytes.Equal(first.priv, again.priv) {
		t.Fatalf("identity did not survive reopen: %v", err)
	}
}

func TestCareReadErrorsAreNotMissingFiles(t *testing.T) {
	for _, name := range []string{"node_identity.key", "care_node_state.json"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
				t.Fatal(err)
			}
			if node, err := OpenP2PCareNode(dir, "a"); node != nil || err == nil || errors.Is(err, ErrStateCorrupt) {
				t.Fatalf("expected read error, got node=%t, err=%v", node != nil, err)
			}
		})
	}
}
