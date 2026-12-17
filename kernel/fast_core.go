package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"sync/atomic"
)

// AtomicLeaseCAS implements a lock-free multi-window lease arbiter using a single packed uint64:
// upper 32 bits = monotonic lease_epoch, lower 32 bits = holder_id (0 = free).
// Padded to a full 128-byte Apple Silicon L1 cache line to eliminate false-sharing stalls!
type AtomicLeaseCAS struct {
	state atomic.Uint64
	_     [120]byte // 128B L1 cache-line isolation
}

// TryClaim atomically claims the lease if free (holder==0), returning the new monotonic epoch.
func (a *AtomicLeaseCAS) TryClaim(holderID uint32) (epoch uint32, ok bool) {
	if holderID == 0 {
		return 0, false
	}
	for {
		cur := a.state.Load()
		curHolder := uint32(cur & 0xffffffff)
		if curHolder != 0 {
			return 0, false
		}
		nextEpoch := uint32(cur>>32) + 1
		next := (uint64(nextEpoch) << 32) | uint64(holderID)
		if a.state.CompareAndSwap(cur, next) {
			return nextEpoch, true
		}
	}
}

// Release atomically releases the lease ONLY if (epoch, holderID) still matches (prevents stale release).
func (a *AtomicLeaseCAS) Release(epoch, holderID uint32) bool {
	want := (uint64(epoch) << 32) | uint64(holderID)
	next := uint64(epoch) << 32 // holder becomes 0, epoch preserved monotonically
	return a.state.CompareAndSwap(want, next)
}

// FastAEAD wraps a pre-initialized hardware-accelerated AES-256-GCM cipher for zero-alloc
// sub-microsecond authenticated encryption and decryption (master key derived once at unlock).
type FastAEAD struct {
	gcm cipher.AEAD
}

func NewFastAEAD(key [32]byte) (*FastAEAD, error) {
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	return &FastAEAD{gcm: gcm}, nil
}

// SealInto encrypts plaintext into caller-supplied dst (0 heap allocations when cap(dst) suffices).
func (f *FastAEAD) SealInto(dst, nonce, plaintext, aad []byte) []byte {
	return f.gcm.Seal(dst[:0], nonce, plaintext, aad)
}

// OpenInto decrypts and authenticates ciphertext into caller-supplied dst (0 heap allocations).
func (f *FastAEAD) OpenInto(dst, nonce, ciphertext, aad []byte) ([]byte, error) {
	return f.gcm.Open(dst[:0], nonce, ciphertext, aad)
}
