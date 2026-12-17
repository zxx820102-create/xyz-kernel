package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
)

func TestLoveHealingIndexKLineCoSignedCareAndHonestCrisisShock(t *testing.T) {
	pubA, privA, _ := ed25519.GenerateKey(rand.Reader)
	pubB, privB, _ := ed25519.GenerateKey(rand.Reader)
	pubW, privW, _ := ed25519.GenerateKey(rand.Reader)

	ledger := NewLoveIndexLedger(100.0)
	ledger.RegisterActor("alice", pubA)
	ledger.RegisterActor("bob", pubB)
	ledger.RegisterActor("witness-un", pubW)

	// 1. Anti-Goodhart: self-awarding MUST be rejected!
	if _, err := CreateCoSignedLoveEvent(1, EventVerifiedCare, "alice", privA, "alice", privA, 5.0, 0.9, "self-pump"); err == nil {
		t.Fatalf("expected ERR_LHI_SELF_AWARD_FORBIDDEN")
	}

	// 2. Day 1: Verified mutual care & healing lifts the Love & Healing Index (LHI)
	ev1, err := CreateCoSignedLoveEvent(1, EventVerifiedCare, "alice", privA, "bob", privB, 4.0, 0.95, "helped neighbor recover")
	if err != nil {
		t.Fatalf("CreateCoSignedLoveEvent: %v", err)
	}
	if err := ledger.IngestEvent(ev1); err != nil {
		t.Fatalf("IngestEvent ev1: %v", err)
	}
	// Replay of exact same event MUST be blocked!
	if err := ledger.IngestEvent(ev1); err == nil {
		t.Fatalf("expected ERR_LHI_REPLAY_DETECTED")
	}

	// 3. Day 1: Real-world crisis/war shock honestly pulls the index DOWN inside the same K-line candle!
	evShock, err := CreateCoSignedLoveEvent(1, EventCrisisShock, "witness-un", privW, "bob", privB, 6.0, 0.90, "regional conflict displacement")
	if err != nil {
		t.Fatalf("CreateCoSignedLoveEvent shock: %v", err)
	}
	if err := ledger.IngestEvent(evShock); err != nil {
		t.Fatalf("IngestEvent shock: %v", err)
	}

	// 4. Day 2: Global mutual-aid healing response rebounds the index higher!
	evHeal, err := CreateCoSignedLoveEvent(2, EventHealingOutcome, "bob", privB, "alice", privA, 8.0, 0.98, "community medical aid & reconciliation")
	if err != nil {
		t.Fatalf("CreateCoSignedLoveEvent heal: %v", err)
	}
	if err := ledger.IngestEvent(evHeal); err != nil {
		t.Fatalf("IngestEvent heal: %v", err)
	}

	c1 := ledger.Candles[1]
	c2 := ledger.Candles[2]
	if c1 == nil || c2 == nil {
		t.Fatalf("expected candles for day 1 and day 2")
	}
	if !(c1.High > c1.Open && c1.Low < c1.High && c1.CrisisVolume == 6.0) {
		t.Fatalf("day 1 K-line failed to reflect honest upward care + downward crisis shock: %+v", c1)
	}
	if !(c2.Close > c1.Close && c2.AvgCalibration > 0.95) {
		t.Fatalf("day 2 K-line failed to reflect verified healing rebound: %+v", c2)
	}

	t.Logf("LOVE & HEALING INDEX (LHI K-Line): Day1[O=%.2f H=%.2f L=%.2f C=%.2f care=%.1f crisis=%.1f] -> Day2[O=%.2f H=%.2f L=%.2f C=%.2f cal=%.2f]",
		c1.Open, c1.High, c1.Low, c1.Close, c1.CareVolume, c1.CrisisVolume,
		c2.Open, c2.High, c2.Low, c2.Close, c2.AvgCalibration)
}
