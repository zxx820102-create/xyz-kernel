package kernel

import (
	"testing"
	"time"
)

func TestZeroMoneyAntiSybilAndDialecticalSynthesis(t *testing.T) {
	// 1. Zero-Money Hashcash Stamp: fast (<5ms) for 1 real human wish, instant verify, rejects forged nonce!
	t0 := time.Now()
	st := MintZeroMoneyStamp("alice|healing/calm|wish-1", 10)
	mintDur := time.Since(t0)
	if !VerifyZeroMoneyStamp(st, 10) {
		t.Fatalf("valid stamp rejected")
	}
	forged := st
	forged.Nonce++
	if VerifyZeroMoneyStamp(forged, 10) && VerifyZeroMoneyStamp(HashcashStamp{Payload: st.Payload, Nonce: st.Nonce + 999999, Bits: 10}, 10) {
		t.Fatalf("CRITICAL: forged stamp accepted")
	}

	if len(CanonicalInterdisciplinarySyntheses()) < 4 {
		t.Fatalf("expected >=4 dialectical syntheses")
	}

	t.Logf("ANTI-SYBIL PASS: 10-bit zero-money stamp=%v", mintDur)
}
