package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Finder drops .DS_Store into any folder it opens. In forget's private staging
// folder it must not make forgetting (or saving a sentence again) fail for good.
func TestForgetStageToleratesFinderFiles(t *testing.T) {
	for _, name := range []string{".DS_Store", "._publish.xyze"} {
		t.Run(name, func(t *testing.T) {
			f := newForgetFixture(t)
			stage := filepath.Join(f.dir, ".xyz-forget")
			if err := os.Mkdir(stage, 0o700); err != nil || os.WriteFile(filepath.Join(stage, name), []byte("x"), 0o600) != nil {
				t.Fatal("could not set up the leftover staging folder")
			}
			args := []string{"forget", f.rows[1]["id"], "--yes", "--key", f.keyPath, "--dir", f.dir}
			if err := run(args, nil, &bytes.Buffer{}, false, false); err != nil {
				t.Fatalf("forget: %v", err)
			}
			if _, err := os.Lstat(stage); !os.IsNotExist(err) || f.readsText(t, f.rows[1]["text"]) {
				t.Fatal("stage left behind, or the record still reads")
			}
		})
	}
}

// Files the program did not put there are still left alone.
func TestForgetStageRefusesStrangeFiles(t *testing.T) {
	f := newForgetFixture(t)
	stage := filepath.Join(f.dir, ".xyz-forget")
	if err := os.Mkdir(stage, 0o700); err != nil || os.WriteFile(filepath.Join(stage, "my-notes.txt"), []byte("x"), 0o600) != nil {
		t.Fatal("setup")
	}
	args := []string{"forget", f.rows[1]["id"], "--yes", "--key", f.keyPath, "--dir", f.dir}
	if err := run(args, nil, &bytes.Buffer{}, false, false); err == nil {
		t.Fatal("a stage with a stranger's file was cleared")
	}
	if _, err := os.Lstat(filepath.Join(stage, "my-notes.txt")); err != nil {
		t.Fatal("the stranger's file was removed")
	}
}
