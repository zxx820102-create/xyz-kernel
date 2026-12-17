package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputeHotspotFiltersNoiseAndFindsTemporalCoupling(t *testing.T) {
	dir := t.TempDir()
	mustWrite := func(rel string, lines int) {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(strings.Repeat("x\n", lines)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("kernel/a.go", 300)
	mustWrite("kernel/b.go", 200)
	mustWrite("kernel/version.go", 50)

	raw := strings.Join([]string{
		"COMMIT:noise1", "1\t1\tkernel/version.go",
		"COMMIT:noise2", "1\t1\tkernel/version.go",
		"COMMIT:c1", "20\t5\tkernel/a.go", "12\t3\tkernel/b.go",
		"COMMIT:c2", "15\t4\tkernel/a.go", "10\t2\tkernel/b.go",
		"COMMIT:c3", "18\t6\tkernel/a.go", "8\t1\tkernel/b.go",
	}, "\n")
	commits := parseGitNumstat(raw)
	rep := computeHotspotReport(dir, commits)
	if rep.filteredNoise != 2 || rep.meaningfulCommits != 3 {
		t.Fatalf("noise filter failed: %+v", rep)
	}
	if len(rep.hotspots) != 2 || rep.hotspots[0].file != "kernel/a.go" {
		t.Fatalf("unexpected hotspots: %+v", rep.hotspots)
	}
	if len(rep.couplings) != 1 || rep.couplings[0].coChange != 3 || rep.couplings[0].ratio < 0.99 {
		t.Fatalf("expected temporal coupling a.go <-> b.go, got %+v", rep.couplings)
	}
	printHotspotReport(rep)
}
