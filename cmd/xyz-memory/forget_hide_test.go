package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// putBackOldCopy forgets rows[1] and then puts a copy of the volume as it was
// before the forget back into the vault folder under another name. With reseal
// it is decrypted and sealed again, so its bytes match nothing seen before.
func (f forgetFixture) putBackOldCopy(t *testing.T, name string, reseal bool) {
	t.Helper()
	old, err := os.ReadFile(f.volumes(t)[0])
	if err != nil {
		t.Fatal(err)
	}
	f.cli(t, "--yes")
	if reseal {
		raw, err := openMemory(f.volumes(t)[0], f.key)
		if err != nil {
			t.Fatal(err)
		}
		rows, _ := decode(raw)
		rows = append(rows, f.rows[1])
		raw, _ = encodeRows(rows)
		if err := seal(filepath.Join(f.dir, name), f.key, raw); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(filepath.Join(f.dir, name), old, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A receipt hides its ID wherever it turns up: under any volume name, in any
// bytes. Nothing but the ID is compared.
func TestForgottenIDHiddenInAnyVolume(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		reseal     bool
	}{
		{"byte copy, new name", "vol-restored.xyze", false},
		{"byte copy, name sorts first", "vol-0000.xyze", false},
		{"sealed again, new bytes", "vol-resealed.xyze", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newForgetFixture(t)
			f.putBackOldCopy(t, tc.file, tc.reseal)
			f.checkViews(t, false)
			if st, err := vaultStatsDir(f.dir, f.key); err != nil || st.Total != 2 {
				t.Fatalf("records=%d: %v", st.Total, err)
			}
		})
	}
}

// Forgetting another record rewrites the restored copy; the first record, still
// in that file, must stay hidden.
func TestForgetOtherRecordKeepsFirstHidden(t *testing.T) {
	f := newForgetFixture(t)
	f.putBackOldCopy(t, "vol-restored.xyze", false)
	if n, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); n != 1 || err != nil {
		t.Fatalf("forget: %d %v", n, err)
	}
	for _, r := range f.rows[:2] {
		if res, err := searchVaultDir(f.dir, f.key, r["text"], "", 20); err != nil || len(res.Matches) != 0 {
			t.Fatalf("%q still reads: %v", r["text"], err)
		}
	}
	if st, err := vaultStatsDir(f.dir, f.key); err != nil || st.Total != 1 {
		t.Fatalf("records=%d: %v", st.Total, err)
	}
}

// Receipts that an older build left as a plaintext SHA-256 log hide the same way.
func TestLegacyReceiptHidesToo(t *testing.T) {
	f := newForgetFixture(t)
	sum := sha256.Sum256([]byte(f.rows[1]["id"]))
	line := `{"id_sha256":"` + hex.EncodeToString(sum[:]) + `","time":"2026-01-11T12:12:12Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(f.dir, "forget-receipts.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	f.checkViews(t, false)
}

// A damaged receipt must not lock the vault: everything reads, as on main.
func TestDamagedReceiptStillReads(t *testing.T) {
	f := newForgetFixture(t)
	f.putBackOldCopy(t, "vol-restored.xyze", false)
	if err := os.WriteFile(filepath.Join(f.dir, "forget-receipts.xyze"), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.checkViews(t, true)
	if st, err := vaultStatsDir(f.dir, f.key); err != nil || st.Total != 3 {
		t.Fatalf("records=%d: %v", st.Total, err)
	}
}
