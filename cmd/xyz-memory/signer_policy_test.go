package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func buildSignedTestCartridge(t *testing.T, outPath string, priv ed25519.PrivateKey) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "examples", "cartridges", "systems-engineering.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	tbl, err := chain.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	edges, nodes := tbl.Tables()
	m := tbl.Manifest()
	cm := cosmosManifest{
		FormatVersion: "xyz-chain-v1", Algorithm: m.Algorithm, Root: m.Root,
		SrcSHA: m.SrcSHA, ProjectionSHA: m.ProjectionSHA,
		EdgesSHA: m.EdgesSHA, NodesSHA: m.NodesSHA,
		EdgeCount: m.EdgeCount, NodeCount: m.NodeCount,
	}
	mRaw, _ := json.MarshalIndent(cm, "", "  ")
	store := core.NewContentBlobStore()
	layer := core.NewBaseCoWLayer("cosmos-chain", store)
	layer.Author = "xyz-enterprise-signer"
	layer.Write("edges.tsv", edges)
	layer.Write("nodes.tsv", nodes)
	layer.Write("manifest.json", append(mRaw, '\n'))
	if _, err := core.ExportSignedCoWToCapsule(outPath, []*core.CoWLayer{layer}, store, priv); err != nil {
		t.Fatal(err)
	}
}

func TestTrustedSignerAllowlistEnforcesEd25519(t *testing.T) {
	dir := t.TempDir()
	vaultDir := filepath.Join(dir, "vault")
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	trustedPub, trustedPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, untrustedPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubHex := hex.EncodeToString(trustedPub)
	if err := os.WriteFile(filepath.Join(dir, "trusted_signers.txt"), []byte("# Enterprise allowlist\n"+pubHex+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	unsignedPath := filepath.Join(dir, "unsigned.xyz")
	untrustedPath := filepath.Join(dir, "untrusted.xyz")
	trustedPath := filepath.Join(dir, "trusted.xyz")
	buildSignedTestCartridge(t, unsignedPath, nil)
	buildSignedTestCartridge(t, untrustedPath, untrustedPriv)
	buildSignedTestCartridge(t, trustedPath, trustedPriv)

	var key [32]byte
	tok := "signer-policy-tok"
	h := newStudioHandler(vaultDir, key, tok)
	upload := func(name, srcPath string) *httptest.ResponseRecorder {
		b, _ := os.ReadFile(srcPath)
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/cosmos/install?name="+name, bytes.NewReader(b))
		req.Header.Set("X-XYZ-Memory-Token", tok)
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. Unsigned and untrusted-key cartridges MUST be rejected fail-closed (400).
	if rr := upload("unsigned.xyz", unsignedPath); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "unsigned") {
		t.Fatalf("unsigned cartridge must be rejected: %d %s", rr.Code, rr.Body.String())
	}
	if rr := upload("untrusted.xyz", untrustedPath); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "allowlist") {
		t.Fatalf("untrusted signer must be rejected: %d %s", rr.Code, rr.Body.String())
	}

	// 2. Trusted-key signed cartridge MUST pass, install, and expose signer_pub_hex.
	if rr := upload("trusted.xyz", trustedPath); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), pubHex) {
		t.Fatalf("trusted signed cartridge should pass: %d %s", rr.Code, rr.Body.String())
	}

	// 3. Env var allowlist & invalid pubkey hex fail closed.
	t.Setenv("XYZ_TRUSTED_SIGNERS", "not-valid-hex")
	if _, err := loadTrustedSigners(vaultDir); err == nil {
		t.Fatalf("invalid env pubkey hex must fail closed")
	}
	t.Setenv("XYZ_TRUSTED_SIGNERS", pubHex)
	if err := enforceTrustedSigner("", pubHex); err != nil {
		t.Fatalf("valid env pubkey should pass: %v", err)
	}
}
