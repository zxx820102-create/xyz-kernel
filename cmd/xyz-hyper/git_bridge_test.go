package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitToXYZBidirectionalBridgeRoundTrip(t *testing.T) {
	srcRepo := t.TempDir()
	dstRepo := t.TempDir()
	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}

	// 1. Initialize a clean throwaway source Git repo with one commit.
	runGit(srcRepo, "init", "-q")
	runGit(srcRepo, "config", "user.name", "xyz-test")
	runGit(srcRepo, "config", "user.email", "test@example.invalid")
	if err := os.WriteFile(filepath.Join(srcRepo, "hello.txt"), []byte("shared civilization genome\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(srcRepo, "add", "hello.txt")
	runGit(srcRepo, "commit", "-q", "-m", "initial seed")

	// 2. Seal Git HEAD into a signed .xyz v2.0 capsule.
	outXYZ := filepath.Join(t.TempDir(), "git-seed.xyz")
	m, capObj, err := SealGitRangeToXYZ(srcRepo, "HEAD", outXYZ)
	if err != nil {
		t.Fatalf("SealGitRangeToXYZ failed: %v", err)
	}
	if m.HeadOID == "" || capObj.RootMerkleHex == "" || capObj.SigHex == "" {
		t.Fatalf("expected signed capsule & head OID, got m=%+v cap=%+v", m, capObj)
	}

	// 3. Initialize an empty destination Git repo and unseal the .xyz capsule into quarantine ref.
	runGit(dstRepo, "init", "-q")
	m2, ref, err := UnsealXYZToGitRef(dstRepo, outXYZ, false)
	if err != nil {
		t.Fatalf("UnsealXYZToGitRef failed: %v", err)
	}
	if m2.HeadOID != m.HeadOID || !strings.HasPrefix(ref, "refs/xyz/capsules/") {
		t.Fatalf("unseal mismatch: m2=%+v ref=%q", m2, ref)
	}
	fetchedOID := runGit(dstRepo, "rev-parse", ref)
	if fetchedOID != m.HeadOID {
		t.Fatalf("quarantine ref OID mismatch: got %s want %s", fetchedOID, m.HeadOID)
	}
}
