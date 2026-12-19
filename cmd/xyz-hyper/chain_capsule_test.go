package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func TestChainPackVerifyAndQueryCapsule(t *testing.T) {
	src := filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv")
	capPath := filepath.Join(t.TempDir(), "cosmos.xyz")

	var packBuf bytes.Buffer
	if err := runChain([]string{"pack", src, "--out", capPath}, &packBuf); err != nil {
		t.Fatalf("chain pack failed: %v", err)
	}
	var packed chainCapsuleReceipt
	if err := json.Unmarshal(packBuf.Bytes(), &packed); err != nil {
		t.Fatalf("pack receipt JSON invalid: %v", err)
	}
	if packed.Status != "packed" || packed.EdgeCount == 0 || packed.NodeCount == 0 || packed.RootMerkleHex == "" {
		t.Fatalf("unexpected pack receipt: %+v", packed)
	}

	var verBuf bytes.Buffer
	if err := runChain([]string{"verify", capPath}, &verBuf); err != nil {
		t.Fatalf("chain verify failed: %v", err)
	}
	var verified chainCapsuleReceipt
	if err := json.Unmarshal(verBuf.Bytes(), &verified); err != nil {
		t.Fatalf("verify receipt JSON invalid: %v", err)
	}
	if verified.Status != "verified" || verified.CapsuleSHA != packed.CapsuleSHA || verified.ProjectionSHA != packed.ProjectionSHA {
		t.Fatalf("verify mismatch: packed=%+v verified=%+v", packed, verified)
	}

	// Verify transparent .xyz capsule querying matches raw TSV reach/path/gaps/spectrum/dag identically.
	var rawReach, capReach chain.Report
	var b1, b2 bytes.Buffer
	if err := runChain([]string{"reach", src}, &b1); err != nil {
		t.Fatal(err)
	}
	if err := runChain([]string{"reach", capPath}, &b2); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b1.Bytes(), &rawReach); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b2.Bytes(), &capReach); err != nil {
		t.Fatal(err)
	}
	if rawReach.A.Count != capReach.A.Count || rawReach.B.Regular != capReach.B.Regular || rawReach.B.Pending != capReach.B.Pending || rawReach.Legacy.Count != capReach.Legacy.Count {
		t.Fatalf("capsule reach mismatch:\nraw=%+v\ncap=%+v", rawReach, capReach)
	}

	for _, args := range [][]string{
		{"path", capPath, "丁", "--mode", "B"},
		{"gaps", capPath, "--mode", "A"},
		{"spectrum", capPath, "--mode", "B"},
		{"dag", capPath},
	} {
		var b bytes.Buffer
		if err := runChain(args, &b); err != nil || !json.Valid(b.Bytes()) {
			t.Fatalf("capsule query %v failed: %v", args, err)
		}
	}
}

func TestChainCapsuleFailClosedTamper(t *testing.T) {
	src := filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv")
	dir := t.TempDir()
	capPath := filepath.Join(dir, "cosmos.xyz")

	// Reject bad CLI flags
	for _, bad := range [][]string{
		{"pack", src},
		{"pack", src, "--out", filepath.Join(dir, "bad.txt")},
		{"pack", src, "--out", capPath, "--mode", "A"},
		{"verify", capPath, "--mode", "A"},
	} {
		var b bytes.Buffer
		if err := runChain(bad, &b); err == nil {
			t.Fatalf("expected error for %v", bad)
		}
	}

	var packBuf bytes.Buffer
	if err := runChain([]string{"pack", src, "--out", capPath}, &packBuf); err != nil {
		t.Fatal(err)
	}

	// 1. 1-bit tamper on compressed .xyz file must fail closed
	rawCap, err := os.ReadFile(capPath)
	if err != nil {
		t.Fatal(err)
	}
	flipped := append([]byte(nil), rawCap...)
	flipped[len(flipped)-1] ^= 0x01
	tamperedPath := filepath.Join(dir, "tampered.xyz")
	if err := os.WriteFile(tamperedPath, flipped, 0o600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := runChain([]string{"verify", tamperedPath}, &b); err == nil {
		t.Fatal("expected 1-bit tamper to fail closed")
	}

	// 2. Extra file inside valid .xyz capsule must fail closed
	_, _, layers, err := core.ImportAndVerifyCapsule(capPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := layers[chainCapsuleBranch]
	eBytes, _, _ := orig.Read("edges.tsv")
	nBytes, _, _ := orig.Read("nodes.tsv")
	mBytes, _, _ := orig.Read("manifest.json")

	extraStore := core.NewContentBlobStore()
	extraLayer := core.NewBaseCoWLayer(chainCapsuleBranch, extraStore)
	extraLayer.Write("edges.tsv", eBytes)
	extraLayer.Write("nodes.tsv", nBytes)
	extraLayer.Write("manifest.json", mBytes)
	extraLayer.Write("extra.txt", []byte("sneaky"))
	extraPath := filepath.Join(dir, "extra.xyz")
	if _, err := core.ExportCoWToCapsule(extraPath, []*core.CoWLayer{extraLayer}, extraStore); err != nil {
		t.Fatal(err)
	}
	if err := runChain([]string{"verify", extraPath}, &b); err == nil || !strings.Contains(err.Error(), "条目数") {
		t.Fatalf("expected extra entry rejection, got: %v", err)
	}

	// 3. Mutated nodes.tsv with recomputed manifest hash still fails closed on dual-table rebuild check
	mutNodes := append(append([]byte(nil), nBytes...), []byte("fake\tfake\t\t[]\t[]\t[]\n")...)
	var cm chainCapsuleManifest
	if err := json.Unmarshal(mBytes, &cm); err != nil {
		t.Fatal(err)
	}
	cm.NodesSHA = sha256Hex(mutNodes)
	mutManifest, _ := json.Marshal(cm)
	mutStore := core.NewContentBlobStore()
	mutLayer := core.NewBaseCoWLayer(chainCapsuleBranch, mutStore)
	mutLayer.Write("edges.tsv", eBytes)
	mutLayer.Write("nodes.tsv", mutNodes)
	mutLayer.Write("manifest.json", mutManifest)
	mutPath := filepath.Join(dir, "mutnodes.xyz")
	if _, err := core.ExportCoWToCapsule(mutPath, []*core.CoWLayer{mutLayer}, mutStore); err != nil {
		t.Fatal(err)
	}
	if err := runChain([]string{"verify", mutPath}, &b); err == nil || !strings.Contains(err.Error(), "重建") {
		t.Fatalf("expected dual-table rebuild mismatch rejection, got: %v", err)
	}
}
