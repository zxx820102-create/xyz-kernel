package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHourglassRingGuardEnforcesDAG(t *testing.T) {
	// 1. Live repository must have 0 Hourglass Poset violations.
	live := runHourglassRingGuard(filepath.Join("..", ".."))
	if len(live) != 0 {
		t.Fatalf("live repo has Hourglass Ring violations: %+v", live)
	}

	// 2. Synthetic backward/cross-ring imports must all be caught & blocked.
	tmp := t.TempDir()
	cases := []struct {
		rel  string
		code string
	}{
		{"kernel/gf256/bad.go", "package gf256\nimport _ \"" + xyzModulePrefix + "kernel/chain\"\n"},
		{"kernel/chain/bad.go", "package chain\nimport _ \"" + xyzModulePrefix + "kernel/healing\"\n"},
		{"kernel/healing/bad.go", "package healing\nimport _ \"" + xyzModulePrefix + "kernel\"\n"},
		{"cmd/xyz-memory/bad.go", "package main\nimport _ \"" + xyzModulePrefix + "cmd/xyz-hyper\"\n"},
		{"cmd/xyz-memory/ok.go", "package main\nimport _ \"" + xyzModulePrefix + "kernel/chain\"\n"},
	}
	for _, tc := range cases {
		p := filepath.Join(tmp, filepath.FromSlash(tc.rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(tc.code), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := runHourglassRingGuard(tmp)
	if len(got) != 4 {
		t.Fatalf("expected 4 Hourglass Ring violations, got %d: %+v", len(got), got)
	}
	for _, f := range got {
		if strings.Contains(f.File, "ok.go") {
			t.Fatalf("valid narrow-waist import flagged: %+v", f)
		}
	}
}
