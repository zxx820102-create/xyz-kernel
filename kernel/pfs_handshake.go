package kernel

import (
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

// ForwardSecretSession implements a zero-dependency X25519 Ephemeral Diffie-Hellman (RFC 7748)
// + HKDF-SHA256 (RFC 5869) Perfect Forward Secrecy handshake paired with a 64-packet sliding
// anti-replay window (same core cryptographic principles as WireGuard / TLS 1.3 / Noise).
//
// Fixes the static-key vulnerability in v1 transport:
//   - Every session negotiates a fresh ephemeral X25519 shared secret; even if a long-term
//     identity key leaks years later, recorded past traffic remains mathematically undecryptable.
//   - Sliding anti-replay window rejects duplicate or out-of-window replayed packets fail-closed.
type EphemeralHandshake struct {
	priv *ecdh.PrivateKey
	Pub  []byte // 32-byte X25519 ephemeral public key
}

func NewEphemeralHandshake() (*EphemeralHandshake, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &EphemeralHandshake{priv: priv, Pub: priv.PublicKey().Bytes()}, nil
}

// DeriveForwardSecretKey performs X25519 ECDH with peerPub and runs HKDF-SHA256 bound to
// both ephemeral public keys (transcript binding) + optional PSK for quantum-hybrid defense.
func (e *EphemeralHandshake) DeriveForwardSecretKey(peerPub []byte, psk []byte) ([32]byte, error) {
	var zero [32]byte
	remote, err := ecdh.X25519().NewPublicKey(peerPub)
	if err != nil {
		return zero, fmt.Errorf("ERR_BAD_X25519_PUB: %w", err)
	}
	shared, err := e.priv.ECDH(remote)
	if err != nil {
		return zero, fmt.Errorf("ERR_X25519_ECDH: %w", err)
	}
	// HKDF-Extract(salt=psk, IKM=shared)
	salt := psk
	if len(salt) == 0 {
		salt = make([]byte, 32)
	}
	mac := hmac.New(sha256.New, salt)
	mac.Write(shared)
	prk := mac.Sum(nil)

	// Sort ephemeral pubs lexicographically so both peers derive the identical transcript binding
	pubA, pubB := e.Pub, peerPub
	if string(pubA) > string(pubB) {
		pubA, pubB = pubB, pubA
	}
	// HKDF-Expand(PRK, info="xyz-pfs-v2|" || pubA || pubB || 0x01)
	exp := hmac.New(sha256.New, prk)
	exp.Write([]byte("xyz-pfs-v2|"))
	exp.Write(pubA)
	exp.Write(pubB)
	exp.Write([]byte{0x01})
	var out [32]byte
	copy(out[:], exp.Sum(nil))
	return out, nil
}

// AntiReplayWindow implements a 64-bit sliding bitmap (RFC 6479 / WireGuard style)
// rejecting duplicate or ancient replayed packet sequence numbers in O(1) time and 0 allocs.
type AntiReplayWindow struct {
	highest uint64
	bitmap  uint64
}

func (w *AntiReplayWindow) CheckAndAccept(seq uint64) bool {
	if seq == 0 {
		return false
	}
	if seq > w.highest {
		shift := seq - w.highest
		if shift >= 64 {
			w.bitmap = 1
		} else {
			w.bitmap = (w.bitmap << shift) | 1
		}
		w.highest = seq
		return true
	}
	diff := w.highest - seq
	if diff >= 64 {
		return false // too old (outside replay window)
	}
	bit := uint64(1) << diff
	if (w.bitmap & bit) != 0 {
		return false // REPLAY ATTACK BLOCKED!
	}
	w.bitmap |= bit
	return true
}
