//go:build go1.27

package main

import (
	"bytes"
	"crypto/mldsa"
	"crypto/rand"
	"fmt"

	"github.com/zxx820102-create/xyz-kernel/kernel/capsule"
)

// Applications supply their own verifier for optional signature slots.
// This example trusts only the temporary public key it just generated.
func demoOptionalSignature(c capsule.Capsule) error {
	const algorithm, role = "ml-dsa-65", "demo"
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return err
	}
	pub := key.PublicKey()
	msg := capsule.PQCSigningMessage(c.RootMerkleHex, algorithm, role)
	sig, err := key.Sign(rand.Reader, msg, nil)
	if err != nil {
		return err
	}
	if err := capsule.AttachPQCSignature(&c, algorithm, role, pub.Bytes(), sig); err != nil {
		return err
	}
	verify := func(alg string, signer, message, signature []byte) bool {
		return alg == algorithm && bytes.Equal(signer, pub.Bytes()) &&
			mldsa.Verify(pub, message, signature, nil) == nil
	}
	if err := capsule.VerifyPQCSignatures(c, verify); err != nil {
		return err
	}
	fmt.Printf("Demo ML-DSA-65 signatures verified in memory: %d\n", len(c.PQCSignatures))
	return nil
}
