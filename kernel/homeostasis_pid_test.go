package kernel

import (
	"crypto/sha256"
	"testing"
)

func TestControlTheoryHomeostasisPIDAndGuardedWishSea(t *testing.T) {
	pid := NewHomeostasisPID(100.0, 8, 16)

	// 1. Calm human traffic (50 req/s < 100 carrying capacity) -> stays at effortless 8 bits
	bCalm, sCalm := pid.ObserveLoad(50)
	if bCalm != 8 || sCalm != "calm" {
		t.Fatalf("expected calm 8 bits, got %d (%s)", bCalm, sCalm)
	}

	// 2. Sudden botnet flood (300 req/s) -> PID automatically escalates shield difficulty!
	var bFlood int
	var sFlood string
	for i := 0; i < 6; i++ {
		bFlood, sFlood = pid.ObserveLoad(300)
	}
	if bFlood < 14 || sFlood != "shielded" {
		t.Fatalf("PID failed to escalate under flood: bits=%d state=%s", bFlood, sFlood)
	}

	// 3. Storm passes (40 req/s) -> PID gracefully relaxes back down to effortless calm!
	var bRec int
	var sRec string
	for i := 0; i < 20; i++ {
		bRec, sRec = pid.ObserveLoad(40)
	}
	if bRec > 9 || sRec != "calm" {
		t.Fatalf("PID failed to relax after flood: bits=%d state=%s", bRec, sRec)
	}

	// 4. End-to-end Guarded DistributedWishSea: forged/missing stamp REJECTED, valid stamp ACCEPTED!
	key := sha256.Sum256([]byte("homeostasis-key"))
	sea, err := OpenDistributedWishSea(t.TempDir(), &key)
	if err != nil {
		t.Fatalf("open sea: %v", err)
	}
	defer sea.Close()

	// Unstamped spam attempt MUST be rejected fail-closed!
	if _, err := sea.PostWishGuarded("bot-1", "spam", "buy now", true, HashcashStamp{}, pid); err == nil {
		t.Fatalf("CRITICAL: unstamped spam entered public Wish Sea!")
	}
	// Real human mints lightweight adaptive stamp & posts cleanly!
	st := MintZeroMoneyStamp("alice|healing/calm|gentle night", pid.CurrentBits())
	w, err := sea.PostWishGuarded("alice", "healing/calm", "gentle night", true, st, pid)
	if err != nil || w.ID == "" {
		t.Fatalf("valid stamped human wish rejected: %v", err)
	}

	t.Logf("CONTROL-THEORY PID HOMEOSTASIS PASS: calm=%db(%s) -> flood=%db(%s) -> recovered=%db(%s) | guarded WishSea: spam=BLOCKED, human_wish=%s ACCEPTED!",
		bCalm, sCalm, bFlood, sFlood, bRec, sRec, w.ID[:10])
}
