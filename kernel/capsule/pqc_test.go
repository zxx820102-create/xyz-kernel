package capsule

import (
	"crypto/hmac"
	"crypto/sha256"
	"testing"
)

func TestCapsulePQCCryptoAgilitySlot(t *testing.T) {
	payload := []byte("2100-proof civilization record")
	sum := sha256.Sum256(payload)
	c := Capsule{
		FormatVersion: FormatVersionV2,
		BranchCount:   1,
		BlobCount:     1,
		Branches:      []BranchMeta{{Name: "main", Author: "civilization", Overlay: map[string]string{"epoch/2100.txt": string(PQCSigningMessage("x", "a", "r"))[:0]}}},
		Blobs:         map[string][]byte{},
	}
	// Populate real blob hash
	sumHex := ""
	for _, b := range sum {
		const hx = "0123456789abcdef"
		sumHex += string([]byte{hx[b>>4], hx[b&0x0f]})
	}
	c.Branches[0].Overlay["epoch/2100.txt"] = sumHex
	c.Blobs[sumHex] = payload
	c.RootMerkleHex = ComputeRootV2(c.Branches)

	// Deterministic mock PQC verifier (HMAC-SHA256 stand-in for ML-DSA-65 / SLH-DSA).
	mockPub := []byte("ml-dsa-65-demo-pubkey-bytes")
	signMock := func(alg, role string) []byte {
		mac := hmac.New(sha256.New, mockPub)
		mac.Write(PQCSigningMessage(c.RootMerkleHex, alg, role))
		return mac.Sum(nil)
	}
	verifyMock := func(alg string, pub, msg, sig []byte) bool {
		mac := hmac.New(sha256.New, pub)
		mac.Write(msg)
		return hmac.Equal(mac.Sum(nil), sig)
	}

	if err := AttachPQCSignature(&c, "BAD ALG!", "author", mockPub, []byte{1}); err == nil {
		t.Fatalf("invalid algorithm must fail")
	}
	if err := AttachPQCSignature(&c, "ml-dsa-65", "", mockPub, []byte{1}); err == nil {
		t.Fatalf("empty role must fail")
	}
	if err := AttachPQCSignature(&c, "ml-dsa-65", "author", mockPub, signMock("ml-dsa-65", "author")); err != nil {
		t.Fatalf("AttachPQCSignature: %v", err)
	}

	raw, err := EncodeBytes(c)
	if err != nil {
		t.Fatalf("EncodeBytes: %v", err)
	}
	decoded, err := DecodeAndVerifyBytes(raw)
	if err != nil {
		t.Fatalf("DecodeAndVerifyBytes: %v", err)
	}
	if err := VerifyPQCSignatures(decoded, verifyMock); err != nil {
		t.Fatalf("VerifyPQCSignatures valid: %v", err)
	}

	// Duplicate signer for same algorithm must fail.
	dup := decoded
	dup.PQCSignatures = append(dup.PQCSignatures, decoded.PQCSignatures[0])
	if err := VerifyPQCSignatures(dup, verifyMock); err == nil {
		t.Fatalf("duplicate PQC signer must fail")
	}

	// Tampered PQC signature must fail closed.
	bad := decoded
	bad.PQCSignatures = []PQCSignature{{
		Algorithm:    decoded.PQCSignatures[0].Algorithm,
		SignerPubHex: decoded.PQCSignatures[0].SignerPubHex,
		Role:         decoded.PQCSignatures[0].Role,
		SigHex:       "001122",
	}}
	if err := VerifyPQCSignatures(bad, verifyMock); err == nil {
		t.Fatalf("tampered PQC sig must fail")
	}
}
