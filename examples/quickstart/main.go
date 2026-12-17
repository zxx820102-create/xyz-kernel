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

	// 1. Create a universal self-verifying .xyz v2.0 capsule in 4 lines
	store := kernel.NewContentBlobStore()
	base := kernel.NewBaseCoWLayer("main", store)
	base.Author = "quickstart"
	base.Write("hello/world.txt", []byte("Hello from XYZ Sovereign Living Kernel!"))

	capsulePath := filepath.Join(tmpDir, "hello.xyz")
	capObj, err := kernel.ExportCoWToCapsule(capsulePath, []*kernel.CoWLayer{base}, store)
	if err != nil {
		panic(err)
	}
	verified, _, _, err := kernel.ImportAndVerifyCapsule(capsulePath)
	if err != nil {
		panic(err)
	}
	fmt.Printf("[1/2] .xyz v2.0 Capsule verified bit-for-bit | blobs=%d | root=%s\n",
		verified.BlobCount, capObj.RootMerkleHex[:16])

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
