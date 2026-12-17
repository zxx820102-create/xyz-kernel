package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

var oldPublicKey = sha256.Sum256([]byte("xyz-local-healing-sanctuary-key"))

func TestPortalKeyReuseAndIsolation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new")
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := localHealingKey(dir)
	if err != nil || first == oldPublicKey || first == [32]byte{} {
		t.Fatal("missing random key", err)
	}
	fi, err := os.Stat(filepath.Join(dir, "healing.key"))
	if err != nil || fi.Size() != 32 || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0600) {
		t.Fatal("key mode/size", err)
	}
	w, err := srv.sea.PostWishDurable("sample", "test", "new private record", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.sea.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := localHealingKey(dir)
	if err != nil || first != second {
		t.Fatal("lost key on restart", err)
	}
	other, err := localHealingKey(t.TempDir())
	if err != nil || other == first {
		t.Fatal("shared key across directories", err)
	}
	checkPrivateRecord(t, dir, "priv_wish/"+w.ID, second, "new private record")
	checkPrivateRecord(t, dir, "priv_wish/"+w.ID, oldPublicKey, "")
}

func checkPrivateRecord(t *testing.T, dir, id string, key [32]byte, want string) {
	t.Helper()
	store, err := core.OpenUnifiedUltimateStore(filepath.Join(dir, "store"), 16, &key)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	raw, err := store.GetPrivate(id)
	if want == "" {
		if err == nil || len(raw) != 0 {
			t.Fatal("wrong key accepted")
		}
		return
	}
	if err != nil || !bytes.Contains(raw, []byte(want)) {
		t.Fatal("valid record unreadable", err)
	}
}

func TestPortalRejectsRecordAuthenticatedWithPublicConstant(t *testing.T) {
	dir := t.TempDir()
	legacy, err := core.OpenDistributedWishSea(dir, &oldPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	w, err := legacy.PostWishDurable("sample", "test", "legacy sample", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	id := "priv_wish/" + w.ID
	checkPrivateRecord(t, dir, id, oldPublicKey, "legacy sample")
	srv, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.sea.Close(); err != nil {
		t.Fatal(err)
	}
	live, err := readHealingKey(filepath.Join(dir, "healing.key"))
	if err != nil {
		t.Fatal(err)
	}
	checkPrivateRecord(t, dir, id, live, "")
	checkPrivateRecord(t, dir, id, oldPublicKey, "legacy sample")
}

func TestPortalInvalidKeyNeverReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "healing.key")
	if err := os.WriteFile(path, []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHealingPortalServer(dir); err == nil {
		t.Fatal("short key accepted")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "short" {
		t.Fatal("damaged key replaced")
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.WriteFile(path, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := localHealingKey(dir); err == nil {
		t.Fatal("readable key accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.Symlink(path, filepath.Join(other, "healing.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := localHealingKey(other); err == nil {
		t.Fatal("symlink accepted")
	}
}

// Rehearse the offline migration with one known synthetic record. The old
// key is allowed only here; the running server has no fallback to it.
func TestPortalOfflineRewrapSample(t *testing.T) {
	original, dest := t.TempDir(), t.TempDir()
	legacy, err := core.OpenDistributedWishSea(original, &oldPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	w, err := legacy.PostWishDurable("sample", "test", "approved sample", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	key, err := localHealingKey(dest)
	if err != nil {
		t.Fatal(err)
	}
	id := "priv_wish/" + w.ID
	src, err := core.OpenUnifiedUltimateStore(filepath.Join(original, "store"), 16, &oldPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	raw, err := src.GetPrivate(id)
	if err != nil {
		t.Fatal(err)
	}
	dst, err := core.OpenUnifiedUltimateStore(filepath.Join(dest, "store"), 16, &key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dst.PutPrivate(id, raw); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	checkPrivateRecord(t, dest, id, key, "approved sample")
	checkPrivateRecord(t, dest, id, oldPublicKey, "")
	checkPrivateRecord(t, original, id, oldPublicKey, "approved sample")
}
