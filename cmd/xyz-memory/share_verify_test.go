package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// legacyShares builds shares in the pre-1221 "n-<64hex>" format, without checksum or
// fingerprint, so these tests keep proving that already printed shares still work.
func legacyShares(key [32]byte) [3]string {
	var out [3]string
	for idx := byte(1); idx <= 3; idx++ {
		var y [32]byte
		for i := range y {
			y[i] = key[i] ^ gfMul(byte(i*7+1), idx)
		}
		out[idx-1] = fmt.Sprintf("%d-%s", idx, hex.EncodeToString(y[:]))
	}
	return out
}

// keyWithVault makes base/owner.key and one sealed volume in base/vault, the layout start uses.
func keyWithVault(t *testing.T) (base string, key [32]byte) {
	t.Helper()
	base = t.TempDir()
	keyPath, vaultDir, _, err := prepareStartPaths(base)
	if err != nil {
		t.Fatal(err)
	}
	if key, err = loadKey(keyPath); err != nil {
		t.Fatal(err)
	}
	raw, err := encodeRows([]record{makeRecord("text", strings.Repeat("a", 64), "0", "user", "fictional note")})
	if err != nil {
		t.Fatal(err)
	}
	if err := seal(filepath.Join(vaultDir, "vol-test.xyze"), key, raw); err != nil {
		t.Fatal(err)
	}
	return base, key
}

// typo changes one hex digit of the share body, like a copying mistake.
func typo(share string, pos int) string {
	b := []byte(share)
	if b[pos] == 'a' {
		b[pos] = 'b'
	} else {
		b[pos] = 'a'
	}
	return string(b)
}

func recoverCLI(keyPath, s1, s2 string, extra ...string) error {
	args := append([]string{"key-recover", "--key", keyPath, "--s1", s1, "--s2", s2}, extra...)
	return run(args, bytes.NewReader(nil), &bytes.Buffer{}, false, false)
}

func mustBeAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s must not be written, lstat err=%v", path, err)
	}
}

func TestKeyRecoverLegacyTypoFailsClosed(t *testing.T) {
	base, key := keyWithVault(t)
	sh := legacyShares(key)
	restored := filepath.Join(base, "restored.key")
	err := recoverCLI(restored, typo(sh[0], 10), sh[2])
	if err == nil || !strings.Contains(err.Error(), "抄错") {
		t.Fatalf("one mistyped legacy share must fail with a hint, got %v", err)
	}
	mustBeAbsent(t, restored)
	if err := recoverCLI(restored, sh[0], sh[2]); err != nil {
		t.Fatalf("correct legacy shares must still recover: %v", err)
	}
	if got, err := loadKey(restored); err != nil || got != key {
		t.Fatalf("restored key mismatch: %v", err)
	}
}

func TestKeyRecoverNeverOverwritesExistingKey(t *testing.T) {
	base, key := keyWithVault(t)
	sh := legacyShares(key)
	keyPath := filepath.Join(base, "owner.key")
	before, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	err = recoverCLI(keyPath, sh[1], sh[2])
	if err == nil || !strings.Contains(err.Error(), "不会覆盖") {
		t.Fatalf("existing owner.key must be refused, got %v", err)
	}
	if after, _ := os.ReadFile(keyPath); !bytes.Equal(before, after) {
		t.Fatal("existing owner.key changed")
	}
}

func TestKeyRecoverUnreadableVolumeIsNotBlamedOnShares(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits do not make a Windows file unreadable here")
	}
	base, key := keyWithVault(t)
	sh := legacyShares(key)
	if err := os.Chmod(filepath.Join(base, "vault", "vol-test.xyze"), 0o644); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(base, "restored.key")
	err := recoverCLI(restored, sh[0], sh[1])
	if err == nil || !strings.Contains(err.Error(), "不是份额的问题") {
		t.Fatalf("an unreadable vault must not be reported as a typo, got %v", err)
	}
	mustBeAbsent(t, restored)
}

func TestKeyRecoverLegacyNeedsVaultToVerify(t *testing.T) {
	base, key := keyWithVault(t)
	sh := legacyShares(key)
	elsewhere := filepath.Join(t.TempDir(), "owner.key")
	err := recoverCLI(elsewhere, sh[0], sh[1])
	if err == nil || !strings.Contains(err.Error(), "--dir") {
		t.Fatalf("legacy shares with no volume to try must fail closed, got %v", err)
	}
	mustBeAbsent(t, elsewhere)
	if err := recoverCLI(elsewhere, sh[0], sh[1], "--dir", filepath.Join(base, "vault")); err != nil {
		t.Fatalf("--dir must let legacy shares verify against the vault: %v", err)
	}
	if got, err := loadKey(elsewhere); err != nil || got != key {
		t.Fatalf("restored key mismatch: %v", err)
	}
}
