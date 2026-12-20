package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestForgetWindowsStaleLock(t *testing.T) {
	f := newForgetFixture(t)
	stage, moves := f.prepared(t)
	// Simulate losing power after only the first of two volumes was replaced.
	if err := publishForgetMove(f.dir, stage, moves[0]); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(f.dir, ".xyz-forget.lock")
	if err := os.WriteFile(name, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.cli(t, "--yes")
	f.checkViews(t, false)
	f.checkReceipt(t)
	for _, path := range []string{name, stage} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("left %s after recovery: %v", path, err)
		}
	}
	after := forgetFiles(t, f.dir)
	if f.cli(t, "--yes") != forgetResultText(0, true) || !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
		t.Fatal("retry changed the recovered vault")
	}
}

func TestForgetWindowsRejectsForeignLock(t *testing.T) {
	for _, kind := range []string{"nonempty", "hardlink"} {
		t.Run(kind, func(t *testing.T) {
			f := newForgetFixture(t)
			name := filepath.Join(f.dir, ".xyz-forget.lock")
			if kind == "hardlink" {
				other := filepath.Join(f.dir, "other")
				if err := os.WriteFile(other, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Link(other, name); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(name, []byte("unrelated"), 0o600); err != nil {
				t.Fatal(err)
			}
			before := forgetFiles(t, f.dir)
			n, err := forgetRecord(f.dir, f.key, f.rows[1]["id"])
			if n != 0 || !errors.Is(err, errPrivate) || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
				t.Fatalf("expected an untouched foreign file and a private-file error: %d, %v", n, err)
			}
		})
	}
}
