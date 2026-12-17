package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunHardGateLiveRepoPasses(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	res, err := RunHardGate(repoRoot)
	if err != nil {
		t.Fatalf("RunHardGate failed: %v", err)
	}
	if !res.Passed() {
		t.Fatalf("expected live repo to pass hard gate, got zeroDeps=%v doctor=%d leaks=%v missing=%v",
			res.ZeroExternalDeps, len(res.DoctorFindings), res.PrivacyLeaks, res.MissingFiles)
	}
}

func TestCheckRepoPrivacyLeaksCatchesHostPathAndKey(t *testing.T) {
	tmp := t.TempDir()
	cleanFile := filepath.Join(tmp, "clean.go")
	if err := os.WriteFile(cleanFile, []byte("package demo\n// safe universal code\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	leaks, err := CheckRepoPrivacyLeaks(tmp)
	if err != nil || len(leaks) != 0 {
		t.Fatalf("expected 0 leaks in clean dir, got %v (err=%v)", leaks, err)
	}

	leakyFile := filepath.Join(tmp, "leak.md")
	leakyPayload := "path=/" + "Users" + "/alice/secret\n-----" + "BEGIN " + "PRIVATE KEY-----\n"
	if err := os.WriteFile(leakyFile, []byte(leakyPayload), 0o600); err != nil {
		t.Fatal(err)
	}
	leaks, err = CheckRepoPrivacyLeaks(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(leaks) < 2 {
		t.Fatalf("expected >=2 detected leaks, got %v", leaks)
	}
}

func TestCheckDocBrokenLinksCatchesMissingTarget(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "README.md"), []byte("See [missing](docs/DOES-NOT-EXIST.md) and [ok](https://example.com)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := CheckDocBrokenLinks(tmp)
	if len(broken) != 1 {
		t.Fatalf("expected 1 broken link, got %v", broken)
	}
}
