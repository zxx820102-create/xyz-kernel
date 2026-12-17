package kernel

import (
	"math"
	"testing"
	"time"
)

func TestBitemporalRevocationFirstAndHalfLifeDecay(t *testing.T) {
	l := NewBitemporalLedger()
	t0 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(24 * time.Hour)
	t2 := t0.Add(48 * time.Hour)

	if err := l.Record("wish/1", []byte("v1"), t0, t0); err != nil {
		t.Fatal(err)
	}
	// Retroactive correction recorded at t2, valid from t1
	if err := l.Record("wish/1", []byte("v2"), t1, t2); err != nil {
		t.Fatal(err)
	}

	// Query at knowledge time t1 sees v1; at t2 sees v2 (bitemporal auditability)
	r1, ok, tier := l.QueryAsOf("wish/1", t2, t1)
	if !ok || tier != TierActive || string(r1.Value) != "v1" {
		t.Fatalf("expected v1 at knowledge t1, got ok=%v tier=%s val=%q", ok, tier, r1.Value)
	}
	r2, ok, _ := l.QueryAsOf("wish/1", t2, t2)
	if !ok || string(r2.Value) != "v2" {
		t.Fatalf("expected v2 at knowledge t2, got ok=%v val=%q", ok, r2.Value)
	}

	// Revocation-first: L0 pause hides content immediately, reversible back to active
	if err := l.SetTier("wish/1", TierPausedL0); err != nil {
		t.Fatal(err)
	}
	if _, ok, tier := l.QueryAsOf("wish/1", t2, t2); ok || tier != TierPausedL0 {
		t.Fatalf("L0 paused record must be blocked before reading")
	}
	if err := l.SetTier("wish/1", TierActive); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := l.QueryAsOf("wish/1", t2, t2); !ok {
		t.Fatalf("L0 pause should be reversible")
	}

	// L2 forgetting is irreversible and blocks both reads and re-recording
	if err := l.SetTier("wish/1", TierForgottenL2); err != nil {
		t.Fatal(err)
	}
	if err := l.SetTier("wish/1", TierActive); err == nil {
		t.Fatalf("L2 forgotten must be irreversible")
	}
	if err := l.Record("wish/1", []byte("resurrect"), t2, t2); err == nil {
		t.Fatalf("L2 forgotten must reject resurrection")
	}

	// 45-day half-life decay
	w := MemoryDecayWeight(45*24*time.Hour, 45*24*time.Hour)
	if math.Abs(w-0.5) > 1e-9 {
		t.Fatalf("expected 0.5 at 1 half-life, got %f", w)
	}
}
