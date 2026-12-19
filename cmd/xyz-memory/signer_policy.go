package main

import (
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// loadTrustedSigners reads optional Ed25519 public-key hex allowlist from
// <parent(vaultDir)>/trusted_signers.txt and/or XYZ_TRUSTED_SIGNERS env var.
// An empty slice means open personal/community mode; a non-empty slice enforces
// fail-closed Ed25519 provenance verification on all causal cartridges.
func loadTrustedSigners(vaultDir string) ([]string, error) {
	var rawTokens []string
	if vaultDir != "" {
		policyFile := filepath.Join(filepath.Dir(filepath.Clean(vaultDir)), "trusted_signers.txt")
		if b, err := os.ReadFile(policyFile); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
				if line != "" {
					rawTokens = append(rawTokens, line)
				}
			}
		}
	}
	if env := strings.TrimSpace(os.Getenv("XYZ_TRUSTED_SIGNERS")); env != "" {
		for _, tok := range strings.Split(env, ",") {
			if tok = strings.TrimSpace(tok); tok != "" {
				rawTokens = append(rawTokens, tok)
			}
		}
	}
	if len(rawTokens) == 0 {
		return nil, nil
	}
	allowed := make([]string, 0, len(rawTokens))
	for _, tok := range rawTokens {
		low := strings.ToLower(tok)
		raw, err := hex.DecodeString(low)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, errors.New("trusted signer policy contains invalid Ed25519 pubkey hex")
		}
		allowed = append(allowed, low)
	}
	return allowed, nil
}

func enforceTrustedSigner(vaultDir, signerPubHex string) error {
	allowed, err := loadTrustedSigners(vaultDir)
	if err != nil {
		return err
	}
	if len(allowed) == 0 {
		return nil
	}
	got := strings.ToLower(strings.TrimSpace(signerPubHex))
	if got == "" {
		return errors.New("trusted signer policy active: unsigned cartridge rejected")
	}
	for _, pub := range allowed {
		if len(got) == len(pub) && subtle.ConstantTimeCompare([]byte(got), []byte(pub)) == 1 {
			return nil
		}
	}
	return errors.New("trusted signer policy active: cartridge signer not in allowlist")
}
