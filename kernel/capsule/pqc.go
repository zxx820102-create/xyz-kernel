package capsule

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// PQCSignature provides algorithm-agile, self-describing post-quantum signature
// slots (e.g. ml-dsa-65 / FIPS 204, slh-dsa-sha2-128s / FIPS 205, or future
// 2035-2100 schemes) on a .xyz v2.0 container without breaking wire compatibility.
type PQCSignature struct {
	Algorithm    string `json:"algorithm"`
	SignerPubHex string `json:"signer_pub_hex"`
	Role         string `json:"role"`
	SigHex       string `json:"sig_hex"`
}

// PQCVerifier verifies one post-quantum signature over canonical domain-separated bytes.
type PQCVerifier func(algorithm string, pub, msg, sig []byte) bool

// PQCSigningMessage returns the canonical domain-separated bytes signed by a PQC key.
func PQCSigningMessage(rootMerkleHex, algorithm, role string) []byte {
	return []byte("xyz-pqc-v2|" + rootMerkleHex + "|" + algorithm + "|" + role)
}

func validPQCAlgorithm(alg string) bool {
	if len(alg) < 3 || len(alg) > 64 {
		return false
	}
	for _, r := range alg {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_'
		if !ok {
			return false
		}
	}
	return true
}

// AttachPQCSignature appends a validated post-quantum signature slot to c.
func AttachPQCSignature(c *Capsule, alg, role string, pub, sig []byte) error {
	alg = strings.TrimSpace(alg)
	role = strings.TrimSpace(role)
	if !validPQCAlgorithm(alg) {
		return fmt.Errorf("ERR_XYZ_PQC_BAD_ALGORITHM:%q", alg)
	}
	if role == "" {
		return fmt.Errorf("ERR_XYZ_PQC_EMPTY_ROLE")
	}
	if len(pub) == 0 || len(sig) == 0 {
		return fmt.Errorf("ERR_XYZ_PQC_EMPTY_KEY_OR_SIG")
	}
	c.PQCSignatures = append(c.PQCSignatures, PQCSignature{
		Algorithm:    alg,
		SignerPubHex: hex.EncodeToString(pub),
		Role:         role,
		SigHex:       hex.EncodeToString(sig),
	})
	return nil
}

// VerifyPQCSignatures validates structural invariants on all PQC signature slots
// and, when verifier != nil, cryptographically verifies every attached PQC signature.
func VerifyPQCSignatures(c Capsule, verifier PQCVerifier) error {
	seen := make(map[string]bool, len(c.PQCSignatures))
	for _, ps := range c.PQCSignatures {
		if !validPQCAlgorithm(ps.Algorithm) {
			return fmt.Errorf("ERR_XYZ_PQC_BAD_ALGORITHM:%q", ps.Algorithm)
		}
		if strings.TrimSpace(ps.Role) == "" {
			return fmt.Errorf("ERR_XYZ_PQC_EMPTY_ROLE")
		}
		pub, err := hex.DecodeString(ps.SignerPubHex)
		if err != nil || len(pub) == 0 {
			return fmt.Errorf("ERR_XYZ_PQC_BAD_PUBKEY")
		}
		sig, err := hex.DecodeString(ps.SigHex)
		if err != nil || len(sig) == 0 {
			return fmt.Errorf("ERR_XYZ_PQC_BAD_SIG")
		}
		dedupKey := ps.Algorithm + "|" + ps.SignerPubHex
		if seen[dedupKey] {
			return fmt.Errorf("ERR_XYZ_PQC_DUPLICATE_SIGNER")
		}
		seen[dedupKey] = true
		if verifier != nil {
			msg := PQCSigningMessage(c.RootMerkleHex, ps.Algorithm, ps.Role)
			if !verifier(ps.Algorithm, pub, msg, sig) {
				return fmt.Errorf("ERR_XYZ_PQC_INVALID_SIG:%s", ps.Algorithm)
			}
		}
	}
	return nil
}
