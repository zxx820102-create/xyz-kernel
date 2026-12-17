package kernel

import (
	"bytes"
	"math"
	"testing"
	"time"
)

func TestShannonEntropyOracleAnd128BPaddedAtomicLeaseSpeedup(t *testing.T) {
	// 1. Information Theory: structured text has low entropy -> compress; uniform/encrypted has 8.0 -> bypass!
	structured := bytes.Repeat([]byte("XYZ Sovereign Living Kernel — Information Theory! "), 20)
	hText := ShannonEntropyBitsPerByte(structured)
	if hText >= 5.5 || ShouldBypassCompression(structured) {
		t.Fatalf("structured text should have low entropy and compress, got H=%.3f", hText)
	}
	shannonFloor := ShannonTheoreticalMinBytes(structured)

	// Deterministic full-alphabet uniform bytes (exact H = 8.000 bits/byte, zero CI flakiness).
	randomBuf := make([]byte, 1024)
	for i := range randomBuf {
		randomBuf[i] = byte(i & 0xff)
	}
	t0 := time.Now()
	hRand := ShannonEntropyBitsPerByte(randomBuf)
	bypass := ShouldBypassCompression(randomBuf)
	oracleDur := time.Since(t0)
	if hRand < 7.2 || !bypass {
		t.Fatalf("random bytes should bypass compression, got H=%.3f bypass=%v", hRand, bypass)
	}
	if !ShouldBypassCompression([]byte("tiny")) || ShannonEntropyBitsPerByte(nil) != 0 {
		t.Fatalf("edge cases failed")
	}

	// 2. Measure 128B-padded AtomicLeaseCAS native throughput!
	var lease AtomicLeaseCAS
	const nOps = 200000
	tL := time.Now()
	for i := 0; i < nOps; i++ {
		if ep, ok := lease.TryClaim(1); ok {
			lease.Release(ep, 1)
		}
	}
	nsPerOp := float64(time.Since(tL).Nanoseconds()) / float64(nOps*2)

	t.Logf("INFORMATION THEORY + 128B LEASE: H(text)=%.2fb/B (ShannonFloor=%dB/%dB) | H(rand)=%.2fb/B (bypass=%v in %v) | 128B-Padded AtomicLeaseCAS=%.2fns/op",
		hText, shannonFloor, len(structured), hRand, bypass, oracleDur, nsPerOp)
}

// 自 entropy_oracle.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
// ShannonTheoreticalMinBytes computes Claude Shannon's absolute lossless lower bound in bytes.
func ShannonTheoreticalMinBytes(data []byte) int {
	h := ShannonEntropyBitsPerByte(data)
	minB := int(math.Ceil(float64(len(data)) * h / 8.0))
	if minB < 1 && len(data) > 0 {
		minB = 1
	}
	return minB
}
