package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"
	"math"
	"sync/atomic"
	"time"
)

// LiveNestedLimitConeTensor starts from the canonical multi-cone tensor and replaces
// core XYZ micro-kernel axes with real live measurements on the current machine (<5ms).
func LiveNestedLimitConeTensor() *LimitConeTensor {
	t := DefaultNestedLimitConeTensor()
	t.updateAxisCurrent("xyz.atomic_lease", measureAtomicLeaseNs(20000))
	t.updateAxisCurrent("xyz.merkle_sha256", measureMerkleSHA256Ns(5000))
	t.updateAxisCurrent("xyz.aes256_gcm", measureAES256GCMNs(2000))
	t.updateAxisCurrent("xyz.l1_bloom_index", measureL1BloomLookupNs(10000))
	return t
}

func (t *LimitConeTensor) updateAxisCurrent(id string, current float64) {
	if current <= 0 {
		return
	}
	for i := range t.Axes {
		if t.Axes[i].ID != id {
			continue
		}
		ax := &t.Axes[i]
		ax.Current = current
		if !ax.Impossibility && ax.PhysicalFloor > 0 {
			if ax.LowerIsBetter {
				ax.Log10Gap = math.Log10(ax.Current / ax.PhysicalFloor)
			} else {
				ax.Log10Gap = math.Log10(ax.PhysicalFloor / ax.Current)
			}
			if ax.Log10Gap < 0 {
				ax.Log10Gap = 0
			}
		}
		return
	}
}

func measureAtomicLeaseNs(iters int) float64 {
	var slot struct {
		v atomic.Uint64
		_ [120]byte
	}
	start := time.Now()
	for i := 0; i < iters; i++ {
		cur := uint64(i)
		slot.v.CompareAndSwap(cur, cur+1)
	}
	return float64(time.Since(start).Nanoseconds()) / float64(iters)
}

func measureMerkleSHA256Ns(iters int) float64 {
	var buf [80]byte
	var sum [32]byte
	start := time.Now()
	for i := 0; i < iters; i++ {
		buf[0] = byte(i)
		sum = sha256.Sum256(buf[:])
	}
	_ = sum
	return float64(time.Since(start).Nanoseconds()) / float64(iters)
}

func measureAES256GCMNs(iters int) float64 {
	var key [32]byte
	var nonce [12]byte
	plain := make([]byte, 64)
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return 0
	}
	aead, err := cipher.NewGCM(blk)
	if err != nil {
		return 0
	}
	dst := make([]byte, 0, 128)
	out := make([]byte, 0, 128)
	start := time.Now()
	for i := 0; i < iters; i++ {
		nonce[0] = byte(i)
		nonce[1] = byte(i >> 8)
		ct := aead.Seal(dst[:0], nonce[:], plain, nil)
		pt, err := aead.Open(out[:0], nonce[:], ct, nil)
		if err != nil || len(pt) != len(plain) {
			return 0
		}
	}
	return float64(time.Since(start).Nanoseconds()) / float64(iters)
}

func measureL1BloomLookupNs(iters int) float64 {
	idx := NewNanoIndex(4096)
	keys := make([]string, 1024)
	for i := range keys {
		keys[i] = fmt.Sprintf("k-%04d", i)
		idx.Insert(keys[i], uint32(i+1))
	}
	start := time.Now()
	hits := 0
	for i := 0; i < iters; i++ {
		if _, _, ok := idx.LookupZeroAlloc(keys[i&1023]); ok {
			hits++
		}
	}
	if hits != iters {
		return 0
	}
	return float64(time.Since(start).Nanoseconds()) / float64(iters)
}
