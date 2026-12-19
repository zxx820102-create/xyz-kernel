package capsule

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestCapsuleRing0AndMultiReviewerCoSign(t *testing.T) {
	payload := []byte("hello ring0 capsule")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])

	c := Capsule{
		FormatVersion: FormatVersionV2,
		BranchCount:   2,
		BlobCount:     1,
		Branches: []BranchMeta{
			{Name: "main", Author: "alice", Overlay: map[string]string{"docs/readme.md": sumHex}},
			{Name: "review", Author: "bob", Parent: "main", Overlay: map[string]string{"docs/notes.md": sumHex}, Whiteouts: []string{"docs/old.md"}},
		},
		Blobs: map[string][]byte{sumHex: payload},
	}
	c.RootMerkleHex = ComputeRootV2(c.Branches)

	_, authorPriv, _ := ed25519.GenerateKey(rand.Reader)
	_, rev1Priv, _ := ed25519.GenerateKey(rand.Reader)
	_, rev2Priv, _ := ed25519.GenerateKey(rand.Reader)

	Sign(&c, authorPriv)
	if err := CoSign(&c, authorPriv, "peer-reviewer"); err == nil {
		t.Fatalf("author self co-sign must be rejected")
	}
	if err := CoSign(&c, rev1Priv, ""); err == nil {
		t.Fatalf("empty co-sign role must be rejected")
	}
	if err := CoSign(&c, rev1Priv, "peer-reviewer"); err != nil {
		t.Fatalf("rev1 CoSign: %v", err)
	}
	if err := CoSign(&c, rev2Priv, "independent-auditor"); err != nil {
		t.Fatalf("rev2 CoSign: %v", err)
	}

	raw, err := EncodeBytes(c)
	if err != nil {
		t.Fatalf("EncodeBytes: %v", err)
	}
	got, err := DecodeAndVerifyBytes(raw)
	if err != nil {
		t.Fatalf("DecodeAndVerifyBytes: %v", err)
	}
	if len(got.CoSignatures) != 2 || got.RootMerkleHex != c.RootMerkleHex {
		t.Fatalf("unexpected decoded capsule: %+v", got)
	}

	tampered := append([]byte(nil), raw...)
	tampered[len(tampered)-5] ^= 0x01
	if _, err := DecodeAndVerifyBytes(tampered); err == nil {
		t.Fatalf("tampered capsule must fail closed")
	}
	if _, err := DecodeAndVerifyBytes([]byte("short")); err == nil {
		t.Fatalf("truncated capsule must fail")
	}
	badMagic := append([]byte(nil), raw...)
	badMagic[0] = 'Z'
	if _, err := DecodeAndVerifyBytes(badMagic); err == nil {
		t.Fatalf("bad magic must fail")
	}
}

func TestCapsulePathDAGAndCoSigGuards(t *testing.T) {
	for _, bad := range []string{"", "a\\b", "/abs", "C:/win", "../escape", "a/./b", "a/CON.txt", "a/trail.", "a/trail "} {
		if _, err := SanitizePath(bad); err == nil {
			t.Fatalf("expected SanitizePath(%q) to fail", bad)
		}
	}
	if got, err := SanitizePath("ok/sub/file.txt"); err != nil || got != "ok/sub/file.txt" {
		t.Fatalf("valid path failed: %q %v", got, err)
	}
	if err := ValidateBranchDAG([]BranchMeta{{Name: ""}}); err == nil {
		t.Fatalf("empty branch name should fail")
	}
	if err := ValidateBranchDAG([]BranchMeta{{Name: "a"}, {Name: "a"}}); err == nil {
		t.Fatalf("duplicate branch should fail")
	}
	if err := ValidateBranchDAG([]BranchMeta{{Name: "a", Parent: "missing"}}); err == nil {
		t.Fatalf("missing parent should fail")
	}
	if err := ValidateBranchDAG([]BranchMeta{{Name: "a", Parent: "b"}, {Name: "b", Parent: "a"}}); err == nil {
		t.Fatalf("cycle should fail")
	}

	_, p1, _ := ed25519.GenerateKey(rand.Reader)
	_, p2, _ := ed25519.GenerateKey(rand.Reader)
	c := Capsule{FormatVersion: FormatVersionV2, RootMerkleHex: "abcd"}
	Sign(&c, p1)
	_ = CoSign(&c, p2, "auditor")
	cBadRole := c
	cBadRole.CoSignatures = []CoSignature{{SignerPubHex: c.CoSignatures[0].SignerPubHex, Role: "other", SigHex: c.CoSignatures[0].SigHex}}
	if err := VerifySignature(cBadRole); err == nil {
		t.Fatalf("tampered co-sig role must fail")
	}
	// Duplicate co-signer with uppercase hex must fail (32-byte key comparison).
	cDup := c
	dupCS := c.CoSignatures[0]
	dupCS.SignerPubHex = strings.ToUpper(dupCS.SignerPubHex)
	cDup.CoSignatures = append(cDup.CoSignatures, dupCS)
	if err := VerifySignature(cDup); err == nil || !strings.Contains(err.Error(), "ERR_XYZ_COSIG_DUPLICATE_SIGNER") {
		t.Fatalf("uppercase duplicate co-signer must fail, got %v", err)
	}
	// Author self co-sign with uppercase hex must fail (32-byte key comparison).
	cSelf := Capsule{FormatVersion: FormatVersionV2, RootMerkleHex: "abcd"}
	Sign(&cSelf, p1)
	selfSig := ed25519.Sign(p1, []byte("xyz-cosig-v2|"+cSelf.RootMerkleHex+"|auditor"))
	cSelf.CoSignatures = []CoSignature{{
		SignerPubHex: strings.ToUpper(cSelf.SignerPubHex),
		Role:         "auditor",
		SigHex:       hex.EncodeToString(selfSig),
	}}
	if err := VerifySignature(cSelf); err == nil || !strings.Contains(err.Error(), "ERR_XYZ_COSIG_MUST_BE_NON_AUTHOR") {
		t.Fatalf("uppercase author self co-sign must fail, got %v", err)
	}
	cBadSig := c
	cBadSig.SigHex = "00"
	if err := VerifySignature(cBadSig); err == nil {
		t.Fatalf("bad primary sig must fail")
	}
}
