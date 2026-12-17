package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

type gitBridgeManifest struct {
	Format         string `json:"format"`
	HeadOID        string `json:"head_oid"`
	RevRange       string `json:"rev_range"`
	FrictionSHA256 string `json:"friction_sha256,omitempty"`
}

// SealGitRangeToXYZ seals a real Git commit range (via `git bundle create`) plus repository
// self-healing evidence into a standard Ed25519-signed .xyz v2.0 capsule verifiable by Go,
// Python 3, Pure Rust, and Browser JS.
func SealGitRangeToXYZ(repoDir, revRange, outXYZ string) (gitBridgeManifest, core.PortableCapsule, error) {
	if revRange == "" {
		revRange = "HEAD"
	}
	oidOut, err := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD").Output()
	if err != nil {
		return gitBridgeManifest{}, core.PortableCapsule{}, fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	headOID := strings.TrimSpace(string(oidOut))

	tmpDir, err := os.MkdirTemp("", "xyz-git-seal-*")
	if err != nil {
		return gitBridgeManifest{}, core.PortableCapsule{}, err
	}
	defer os.RemoveAll(tmpDir)

	bundlePath := filepath.Join(tmpDir, "repo.bundle")
	if out, err := exec.Command("git", "-C", repoDir, "bundle", "create", bundlePath, revRange).CombinedOutput(); err != nil {
		return gitBridgeManifest{}, core.PortableCapsule{}, fmt.Errorf("git bundle create: %v: %s", err, strings.TrimSpace(string(out)))
	}
	bundleBytes, err := os.ReadFile(bundlePath)
	if err != nil {
		return gitBridgeManifest{}, core.PortableCapsule{}, err
	}

	manifest := gitBridgeManifest{
		Format:   "xyz-git-bridge-v1",
		HeadOID:  headOID,
		RevRange: revRange,
	}
	if rawFric, err := os.ReadFile(filepath.Join(repoDir, "sim", "FRICTION.tsv")); err == nil {
		sum := sha256.Sum256(rawFric)
		manifest.FrictionSHA256 = hex.EncodeToString(sum[:])
	}
	manifestBytes, _ := json.MarshalIndent(manifest, "", "  ")

	bs := core.NewContentBlobStore()
	layer := core.NewBaseCoWLayer("main", bs)
	layer.Write("git/repo.bundle", bundleBytes)
	layer.Write("git/manifest.json", manifestBytes)

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return gitBridgeManifest{}, core.PortableCapsule{}, err
	}
	capObj, err := core.ExportSignedCoWToCapsule(outXYZ, []*core.CoWLayer{layer}, bs, priv)
	if err != nil {
		return gitBridgeManifest{}, core.PortableCapsule{}, err
	}
	return manifest, capObj, nil
}

// UnsealXYZToGitRef cryptographically verifies a .xyz v2.0 capsule (Merkle + Ed25519 + blobs),
// validates its embedded Git bundle, and optionally fetches commits into an isolated quarantine
// ref `refs/xyz/capsules/<root8>` without ever mutating HEAD or the working tree.
func UnsealXYZToGitRef(repoDir, inXYZ string, verifyOnly bool) (gitBridgeManifest, string, error) {
	capObj, _, _, err := core.ImportAndVerifyCapsule(inXYZ)
	if err != nil {
		return gitBridgeManifest{}, "", fmt.Errorf("capsule verify failed: %w", err)
	}
	tmpDir, err := os.MkdirTemp("", "xyz-git-unseal-*")
	if err != nil {
		return gitBridgeManifest{}, "", err
	}
	defer os.RemoveAll(tmpDir)

	if _, err := core.UnpackCapsuleBranch(inXYZ, "main", tmpDir); err != nil {
		return gitBridgeManifest{}, "", fmt.Errorf("unpack capsule: %w", err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(tmpDir, "git", "manifest.json"))
	if err != nil {
		return gitBridgeManifest{}, "", fmt.Errorf("missing git/manifest.json: %w", err)
	}
	var manifest gitBridgeManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil || manifest.Format != "xyz-git-bridge-v1" {
		return gitBridgeManifest{}, "", fmt.Errorf("invalid git bridge manifest")
	}
	bundlePath := filepath.Join(tmpDir, "git", "repo.bundle")
	if out, err := exec.Command("git", "-C", repoDir, "bundle", "verify", bundlePath).CombinedOutput(); err != nil {
		return gitBridgeManifest{}, "", fmt.Errorf("git bundle verify failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	ref := "refs/xyz/capsules/" + capObj.RootMerkleHex[:8]
	if !verifyOnly {
		refspec := "+HEAD:" + ref
		if out, err := exec.Command("git", "-C", repoDir, "fetch", bundlePath, refspec).CombinedOutput(); err != nil {
			return gitBridgeManifest{}, "", fmt.Errorf("git fetch into quarantine ref failed: %v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	return manifest, ref, nil
}

func cmdGitSeal(args []string) {
	if len(args) < 3 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper git-seal <out.xyz> [rev-range]\n")
		os.Exit(2)
	}
	rev := argOr(args, 3, "HEAD")
	m, capObj, err := SealGitRangeToXYZ(".", rev, args[2])
	if err != nil {
		fmt.Fprintf(os.Stderr, "git-seal failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("SEALED GIT -> .XYZ v2.0 (Ed25519 signed): %s | head=%s | range=%s | root=%s\n",
		args[2], m.HeadOID[:12], m.RevRange, capObj.RootMerkleHex[:16])
}

func cmdGitUnseal(args []string) {
	if len(args) < 3 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper git-unseal <in.xyz> [--verify-only]\n")
		os.Exit(2)
	}
	verifyOnly := len(args) >= 4 && args[3] == "--verify-only"
	m, ref, err := UnsealXYZToGitRef(".", args[2], verifyOnly)
	if err != nil {
		fmt.Fprintf(os.Stderr, "git-unseal failed: %v\n", err)
		os.Exit(1)
	}
	if verifyOnly {
		fmt.Printf("VERIFIED .XYZ -> GIT BUNDLE (read-only): %s | head=%s | range=%s (OK)\n", args[2], m.HeadOID[:12], m.RevRange)
		return
	}
	fmt.Printf("UNSEALED .XYZ -> GIT QUARANTINE REF: %s | head=%s | fetched=%s (HEAD untouched)\n", args[2], m.HeadOID[:12], ref)
}
