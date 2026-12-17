package kernel

import (
	"bytes"
	"crypto/rand"
	"sync"
	"testing"
)

func TestNanosecCoreCorrectness(t *testing.T) {
	// 1. Lock-free atomic lease: 8 racers -> strictly 1 wins, stale release rejected, re-claim increments epoch
	var lease AtomicLeaseCAS
	var wg sync.WaitGroup
	wins := make(chan uint32, 8)
	for i := uint32(1); i <= 8; i++ {
		wg.Add(1)
		go func(id uint32) {
			defer wg.Done()
			if ep, ok := lease.TryClaim(id); ok && ep == 1 {
				wins <- id
			}
		}(i)
	}
	wg.Wait()
	close(wins)
	if len(wins) != 1 {
		t.Fatalf("expected strictly 1 atomic winner, got %d", len(wins))
	}
	winner := <-wins
	if lease.Release(1, winner+100) {
		t.Fatal("wrong holder release must fail")
	}
	if !lease.Release(1, winner) {
		t.Fatal("valid holder release must succeed")
	}
	if ep2, ok := lease.TryClaim(99); !ok || ep2 != 2 {
		t.Fatalf("expected monotonic epoch 2, got ep=%d ok=%v", ep2, ok)
	}

	// 2. Zero-alloc AES-256-GCM SealInto / OpenInto + tamper check
	var key [32]byte
	_, _ = rand.Read(key[:])
	aead, err := NewFastAEAD(key)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	aad := []byte("rec-1|genesis")
	plain := []byte("hello-nanosec-universe")
	ctBuf := make([]byte, 0, 128)
	ptBuf := make([]byte, 0, 128)
	ct := aead.SealInto(ctBuf, nonce, plain, aad)
	got, err := aead.OpenInto(ptBuf, nonce, ct, aad)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("FastAEAD roundtrip failed: %q err=%v", got, err)
	}
	ct[0] ^= 0x01
	if _, err := aead.OpenInto(ptBuf, nonce, ct, aad); err == nil {
		t.Fatal("tampered ciphertext must fail authentication")
	}
}

func BenchmarkAtomicLeaseClaimRelease(b *testing.B) {
	var lease AtomicLeaseCAS
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ep, ok := lease.TryClaim(1)
		if !ok || !lease.Release(ep, 1) {
			b.Fatal("unexpected CAS failure")
		}
	}
}

func BenchmarkFastAEADSealOpen64B(b *testing.B) {
	var key [32]byte
	aead, _ := NewFastAEAD(key)
	nonce := make([]byte, 12)
	aad := []byte("aad-1")
	plain := make([]byte, 64)
	ctBuf := make([]byte, 0, 128)
	ptBuf := make([]byte, 0, 128)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ct := aead.SealInto(ctBuf, nonce, plain, aad)
		if _, err := aead.OpenInto(ptBuf, nonce, ct, aad); err != nil {
			b.Fatal(err)
		}
	}
}
