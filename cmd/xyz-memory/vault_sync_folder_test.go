package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// scripts/vault_sync_folder.py has its own Python test files. This wrapper runs them from
// `go test`, so make finish and CI (all 3 OSes) keep it continuously verified (R11).
func TestVaultSyncFolderScriptTests(t *testing.T) {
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
	exeName := "xyz-memory"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	exe := filepath.Join(t.TempDir(), exeName)
	if out, err := exec.Command(goBin, "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, script := range []string{"test_vault_sync_folder.py", "test_vault_sync_folder_breakage.py"} {
		cmd := exec.Command(py, "-B", filepath.Join("..", "..", "scripts", script))
		cmd.Env = append(os.Environ(), "XYZ_MEMORY_BIN="+exe, "PGHOST=/nonexistent", "PYTHONUTF8=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("scripts/%s failed: %v\n%s", script, err, out)
		}
	}
}
