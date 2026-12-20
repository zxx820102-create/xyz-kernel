package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Simulate the previous version dying before or during the rename loop.
func TestForgetAbandonedStage(t *testing.T) {
	for _, when := range []string{"empty", "sealed", "partial"} {
		t.Run(when, func(t *testing.T) {
			f := newForgetFixture(t)
			f.extraVolume(t, "z", f.rows[1])
			id := f.rows[1]["id"]
			stage := filepath.Join(f.dir, ".xyz-forget")
			if err := os.Mkdir(stage, 0o700); err != nil {
				t.Fatal(err)
			}
			if when != "empty" {
				files, err := stageForget(f.dir, stage, f.key, id)
				if err != nil || len(files) != 2 {
					t.Fatalf("stage two volumes: %v", err)
				}
				if when == "partial" {
					if err := os.Rename(filepath.Join(stage, filepath.Base(files[0])), files[0]); err != nil {
						t.Fatal(err)
					}
				}
			}
			old := forgetFiles(t, f.dir)
			f.cli(t)
			if !reflect.DeepEqual(old, forgetFiles(t, f.dir)) {
				t.Fatal("preview modified abandoned stage")
			}
			f.cli(t, "--yes")
			if _, err := os.Lstat(stage); !os.IsNotExist(err) {
				t.Fatal("orphaned stage left behind")
			}
			f.checkReceipt(t)
			f.checkViews(t, false)
		})
	}
}
func (f forgetFixture) prepared(t *testing.T) (string, []forgetMove) {
	t.Helper()
	f.extraVolume(t, "z", f.rows[1])
	id := f.rows[1]["id"]
	stage := filepath.Join(f.dir, ".xyz-forget")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	paths, err := stageForget(f.dir, stage, f.key, id)
	if err != nil || len(paths) != 2 {
		t.Fatalf("preparing two volumes: %v", err)
	}
	if err := stageForgetReceipt(f.dir, stage, f.key, id); err != nil {
		t.Fatal(err)
	}
	moves, err := prepareForgetPlan(stage, f.key, append(paths, filepath.Join(f.dir, forgetReceiptFile)))
	if err != nil {
		t.Fatal(err)
	}
	return stage, moves
}

func TestForgetResumePublication(t *testing.T) {
	for _, steps := range []int{0, 1, 2, 3} {
		t.Run([]string{"ready", "partial", "before-receipt", "after-receipt"}[steps], func(t *testing.T) {
			f := newForgetFixture(t)
			stage, moves := f.prepared(t)
			for _, m := range moves[:steps] {
				if err := os.Rename(filepath.Join(stage, m.Name), filepath.Join(f.dir, m.Name)); err != nil {
					t.Fatal(err)
				}
			}
			before := forgetFiles(t, f.dir)
			f.cli(t)
			if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
				t.Fatal("preview completed a pending write")
			}
			bad := f.key
			bad[1] ^= 1
			if _, err := forgetRecord(f.dir, bad, f.rows[1]["id"]); err == nil || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
				t.Fatal("wrong key changed a pending plan")
			}
			f.cli(t, "--yes")
			f.checkReceipt(t)
			f.checkViews(t, false)
			if _, err := os.Lstat(stage); !os.IsNotExist(err) {
				t.Fatal("stage survived completion")
			}
			after := forgetFiles(t, f.dir)
			if f.cli(t, "--yes") != forgetResultText(0, true) || !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
				t.Fatal("second retry changed files")
			}
		})
	}
}

func TestForgetPreservesUnexpectedFiles(t *testing.T) {
	for _, which := range []string{"foreign", "changed-live", "changed-staged"} {
		t.Run(which, func(t *testing.T) {
			f := newForgetFixture(t)
			stage, moves := f.prepared(t)
			path := filepath.Join(stage, "not-owned")
			if which == "changed-live" {
				path = filepath.Join(f.dir, moves[0].Name)
			}
			if which == "changed-staged" {
				path = filepath.Join(stage, moves[0].Name)
			}
			if err := os.WriteFile(path, []byte("unexpected"), 0o600); err != nil {
				t.Fatal(err)
			}
			before := forgetFiles(t, f.dir)
			if _, err := forgetRecord(f.dir, f.key, f.rows[1]["id"]); err == nil || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
				t.Fatal("unexpected file was replaced or discarded")
			}
		})
	}
}
