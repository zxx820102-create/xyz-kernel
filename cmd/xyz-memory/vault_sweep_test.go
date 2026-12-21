package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// scripts/vault_sweep.py has its own Python test file. This wrapper runs it from
// `go test`, so make finish and CI (both run go test ./...) keep it honest.
// Python side uses a throwaway HOME and synthetic text only.
func TestVaultSweepScriptTests(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		if py, err = exec.LookPath("python"); err != nil {
			t.Skip("python not installed")
		}
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not on PATH")
	}
	exe := filepath.Join(t.TempDir(), "xyz-memory")
	if out, err := exec.Command(goBin, "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(py, "-I", "-S", filepath.Join("..", "..", "scripts", "test_vault_sweep.py"))
	cmd.Env = append(os.Environ(), "XYZ_MEMORY_BIN="+exe, "PGHOST=/nonexistent")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("scripts/test_vault_sweep.py failed: %v\n%s", err, out)
	}
}
