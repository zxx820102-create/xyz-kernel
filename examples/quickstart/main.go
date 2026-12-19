package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/zxx820102-create/xyz-kernel/kernel"
)

func main() {
	tmpDir, err := os.MkdirTemp("", "xyz-quickstart-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmpDir)

	// 1. Export a signed .xyz capsule, then co-sign the verified copy in memory.
	// Both keys are temporary demo keys. No human review is implied.
	store := kernel.NewContentBlobStore()
	base := kernel.NewBaseCoWLayer("main", store)
	base.Author = "quickstart"
	base.Write("hello/world.txt", []byte("Hello from XYZ Sovereign Living Kernel!"))

	capsulePath := filepath.Join(tmpDir, "hello.xyz")
	_, author, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	capObj, err := kernel.ExportSignedCoWToCapsule(capsulePath, []*kernel.CoWLayer{base}, store, author)
	if err != nil {
		panic(err)
	}
	verified, _, _, err := kernel.ImportAndVerifyCapsule(capsulePath)
	if err != nil {
		panic(err)
	}
	_, peer, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	if err := kernel.CoSignCapsule(&verified, peer, "demo-peer"); err != nil {
		panic(err)
	}
	if err := kernel.VerifyCapsuleSignature(verified); err != nil {
		panic(err)
	}
	leaf := kernel.ComputeBranchMerkleLeaf(verified.Branches[0])
	fmt.Printf("[1/2] .xyz v2.0 Capsule verified bit-for-bit | blobs=%d | root=%s | main leaf=%x | demo co-signatures=%d\n",
		verified.BlobCount, capObj.RootMerkleHex[:16], leaf[:8], len(verified.CoSignatures))
	if err := demoOptionalSignature(verified); err != nil {
		panic(err)
	}

	// 2. Boot the unified 16-organ CivilizationNervousSystem & process one sovereign request
	ns, err := kernel.BootCivilizationNervousSystem(filepath.Join(tmpDir, "ns"), kernel.EnvBalancedMac, nil)
	if err != nil {
		panic(err)
	}
	defer ns.Close()

	// Demo only: a locally generated root key; a real app passes in the key its owner trusts.
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	appPub, _, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	rootCap, _ := kernel.IssueRootConsent(priv, hex.EncodeToString(pub), "wish", now.Add(-time.Minute), now.Add(time.Hour))
	childCap, _ := kernel.DelegateConsent(rootCap, priv, hex.EncodeToString(appPub), "wish/heal", now.Add(30*time.Minute))
	peerHS, _ := kernel.NewEphemeralHandshake()

	rcpt, err := ns.ProcessLiveRequest([]kernel.ConsentCapability{rootCap, childCap}, pub, "wish/heal",
		peerHS.Pub, "first-wish", []byte("may every life thrive"), now)
	if err != nil {
		panic(err)
	}
	fmt.Printf("[2/2] Sovereign 16-Organ Request complete | latency=%.0fus | pfs=%s | sha=%s\n",
		rcpt.ElapsedUS, rcpt.SessionKeyFP, rcpt.StoredSHA256)
}
