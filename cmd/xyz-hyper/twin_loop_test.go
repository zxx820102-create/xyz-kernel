package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunTwinLoopRepoRoot(t *testing.T) {
	rep := runTwinLoop("../..")
	if !rep.InfinityLoopOK || !rep.YinHumanOK || !rep.YangKernelOK {
		t.Fatalf("expected green twin loop at repo root, got %+v", rep)
	}
	if !rep.GF256Roundtrip || !rep.RetentionPlanOK || rep.HourglassIssues != 0 {
		t.Fatalf("unexpected twin details: %+v", rep)
	}
	if rep.WeakestPlank != "external_non_author_real_export_beta_test" {
		t.Fatalf("unexpected weakest plank: %q", rep.WeakestPlank)
	}
}

func TestRunTwinLoopMissingTwinsReportsBlocker(t *testing.T) {
	empty := t.TempDir()
	rep := runTwinLoop(empty)
	if rep.InfinityLoopOK || rep.YinHumanOK || rep.YangKernelOK {
		t.Fatalf("expected failure on empty repo dir, got %+v", rep)
	}
	if len(rep.Blockers) < 2 || rep.WeakestPlank == "" {
		t.Fatalf("expected explicit blockers, got %+v", rep)
	}
	// Create only xyz-hyper/main.go to verify partial failure reports yin missing.
	hp := filepath.Join(empty, "cmd", "xyz-hyper")
	if err := os.MkdirAll(hp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hp, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep2 := runTwinLoop(empty)
	if !rep2.YangKernelOK || rep2.YinHumanOK || rep2.WeakestPlank != "yin_xyz_memory_missing" {
		t.Fatalf("expected yin_xyz_memory_missing, got %+v", rep2)
	}
}
