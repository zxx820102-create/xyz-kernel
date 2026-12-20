package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func (f forgetFixture) extraVolume(t *testing.T, name string, rows ...record) string {
	t.Helper()
	path := filepath.Join(f.dir, "vol-"+name+".xyze")
	raw, err := encodeRows(rows)
	if err != nil || seal(path, f.key, raw) != nil {
		t.Fatal("could not add fixture volume")
	}
	return path
}

func TestForgetAcrossVolumes(t *testing.T) {
	f := newForgetFixture(t)
	id := f.rows[1]["id"]
	first := f.volumes(t)[0]
	only := f.extraVolume(t, "only", f.rows[1])
	untouched := f.extraVolume(t, "separate", f.rows[0])
	before := forgetFiles(t, f.dir)
	other := &vaultCache{entries: make(map[volCacheKey]*cachedVaultEntry)}
	snap, err := other.snapshot(f.dir, f.key)
	if err != nil || len(snap.byID) != 3 || snap.byID[id] == nil {
		t.Fatalf("duplicate ID not coalesced: %v", err)
	}
	if f.cli(t, "--yes") != forgetResultText(1, true) {
		t.Fatal("expected one logical deletion across two volumes")
	}
	after := forgetFiles(t, f.dir)
	if !bytes.Equal(before[untouched], after[untouched]) || len(after) != 4 {
		t.Fatal("unrelated volume changed, or a file was lost/left behind")
	}
	for _, path := range []string{first, only} {
		for _, b := range after {
			if containsOldBlock(before[path], b) {
				t.Fatal("old volume block survived")
			}
		}
	}
	raw, err := openMemory(only, f.key)
	rows, decodeErr := decode(raw)
	if err != nil || decodeErr != nil || len(rows) != 0 {
		t.Fatal("last-record volume did not reopen as an empty vault")
	}
	snap, err = other.snapshot(f.dir, f.key)
	if err != nil || len(snap.byID) != 2 || snap.byID[id] != nil {
		t.Fatal("a second reader still sees the forgotten record")
	}
	f.checkViews(t, false)
	f.checkReceipt(t)
}

func TestForgetPreflight(t *testing.T) {
	for _, tc := range []string{"conflicting-copy", "bad-volume", "wrong-key", "receipt-dir", "truncated", "extra-field", "other-writer"} {
		t.Run(tc, func(t *testing.T) {
			f := newForgetFixture(t)
			key := f.key
			receipt := filepath.Join(f.dir, "forget-receipts.jsonl")
			var err error
			switch tc {
			case "conflicting-copy":
				r := maps.Clone(f.rows[1])
				r["text"] = "different"
				f.extraVolume(t, "z", r)
			case "bad-volume":
				err = os.WriteFile(filepath.Join(f.dir, "vol-z.xyze"), []byte("bad"), 0o600)
			case "wrong-key":
				key[7] ^= 1
			case "receipt-dir":
				err = os.Mkdir(receipt, 0o700)
			case "truncated":
				err = os.WriteFile(receipt, []byte("{"), 0o600)
			case "extra-field":
				err = os.WriteFile(receipt, []byte(`{"id_sha256":"`+hash+`","time":"2026-01-11T12:12:12Z","text":"not a receipt"}`+"\n"), 0o600)
			case "other-writer":
				checkForgetBusy(t, f)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			before := forgetFiles(t, f.dir)
			if n, err := forgetRecord(f.dir, key, f.rows[1]["id"]); n != 0 || err == nil {
				t.Fatal("failure reported success")
			}
			if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
				t.Fatal("preflight failure changed files")
			}
			if _, err := os.Lstat(filepath.Join(f.dir, ".xyz-forget")); !os.IsNotExist(err) {
				t.Fatal("left staging files")
			}
		})
	}
}

func checkForgetBusy(t *testing.T, f forgetFixture) {
	t.Helper()
	// Snapshot both live and staged ciphertext outside the exclusive lock.
	// Windows denies even read-only opens of a live writer's lock file.
	f.prepared(t)
	before := forgetFiles(t, f.dir)
	lock, err := lockForget(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	n, err := forgetRecord(f.dir, f.key, f.rows[1]["id"])
	if closeErr := lock.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if n != 0 || !errors.Is(err, errForgetBusy) {
		t.Fatalf("second writer: got %d, %v, want 0 and busy", n, err)
	}
	if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("second writer changed live or staged files")
	}
	f.cli(t, "--yes")
	f.checkViews(t, false)
	f.checkReceipt(t)
}

func TestForgetDefaultAndInvalid(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	for _, args := range [][]string{{}, {hash[:12], "--yes"}, {hash, hash}, {hash, "--yes", "--yes"}, {hash, "--key"}, {hash, "--dir", "x"}, {hash, "--key", "--yes"}, {hash, "--unknown"}, {hash, "--dir", "x", "--dir", "y"}, {hash, "--key", "x", "--dir", ""}} {
		if _, err := parse(append([]string{"forget"}, args...)); err == nil {
			t.Fatalf("accepted invalid command %v", args)
		}
	}
	if err := run([]string{"forget", hash}, nil, io.Discard, false, false); err == nil || len(forgetFiles(t, home)) != 0 {
		t.Fatal("preview initialized a missing key")
	}
	kp, dir, err := prepareStartPaths("")
	if err != nil || !strings.HasPrefix(kp, home+string(os.PathSeparator)) {
		t.Fatalf("isolated default vault: %v", err)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	row := makeRecord("text", hash, "one", "note", "an entry")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{row}, 1); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	args := []string{"forget", row["id"]}
	if err := run(args, nil, &out, false, false); !errors.Is(err, errForgetPending) || !strings.Contains(out.String(), row["id"]) {
		t.Fatalf("default preview: %v", err)
	}
	if err := run(append(args, "--yes"), nil, io.Discard, false, false); err != nil {
		t.Fatal(err)
	}
	if stats, err := vaultStatsDir(dir, key); err != nil || stats.Total != 0 {
		t.Fatalf("remaining=%d: %v", stats.Total, err)
	}
	if n, err := forgetRecord(dir, key, ""); err == nil || n != 0 {
		t.Fatal("accepted empty ID")
	}
	if n, err := forgetRecord(filepath.Join(home, "absent"), key, hash); err != nil || n != 0 {
		t.Fatal("missing vault should be a no-op")
	}
}

func TestForgetConcurrent(t *testing.T) {
	f := newForgetFixture(t)
	done := make(chan error, 2)
	want := make(map[string]bool)
	for _, r := range f.rows[:2] {
		id := r["id"]
		want[testReceiptMAC(f.key, "id", id)] = true
		go func() { _, err := forgetRecord(f.dir, f.key, id); done <- err }()
	}
	e1, e2 := <-done, <-done
	if e1 != nil || e2 != nil {
		t.Fatalf("concurrent forget: %v, %v", e1, e2)
	}
	snap, err := defaultVaultCache.snapshot(f.dir, f.key)
	if err != nil || len(snap.byID) != 1 || !sameRecord(snap.byID[f.rows[2]["id"]], f.rows[2]) {
		t.Fatal("lost update")
	}
	b, err := openMemory(filepath.Join(f.dir, "forget-receipts.xyze"), f.key)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n")) {
		var row map[string]string
		if json.Unmarshal(line, &row) != nil || len(row) != 2 || !want[row["id_hmac_sha256"]] {
			t.Fatal("unexpected receipt")
		}
		delete(want, row["id_hmac_sha256"])
	}
	if len(want) != 0 {
		t.Fatal("missing receipt")
	}
}
