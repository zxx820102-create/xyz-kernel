package kernel

import (
	"fmt"
	"math"
	"sync"
	"time"
)

// SovereigntyTier implements the 4-tier revocation-first memory sovereignty contract
// absorbed from core/contracts/memory-sovereignty.v1.json:
// revocation is ALWAYS checked BEFORE opening content, index, or AI model input.
type SovereigntyTier string

const (
	TierActive      SovereigntyTier = "active"
	TierPausedL0    SovereigntyTier = "paused_l0"    // temporarily hidden from model/index; reversible
	TierEscrowedL1  SovereigntyTier = "escrowed_l1"  // locked in owner escrow; requires explicit re-consent
	TierForgottenL2 SovereigntyTier = "forgotten_l2" // irreversible cryptographic forgetting tombstone
)

// BitemporalRecord tracks dual-time truth: when a fact was valid in the world (ValidAt)
// versus when the ledger learned it (RecordedAt), without ever rewriting history.
type BitemporalRecord struct {
	Key        string
	Value      []byte
	ValidAt    time.Time
	RecordedAt time.Time
}

// BitemporalLedger is a fail-closed, revocation-first, dual-time memory authority with
// natural 45-day half-life decay weighting (absorbed from memory-decay-v1.json).
type BitemporalLedger struct {
	mu      sync.RWMutex
	tiers   map[string]SovereigntyTier
	records map[string][]BitemporalRecord
}

func NewBitemporalLedger() *BitemporalLedger {
	return &BitemporalLedger{
		tiers:   make(map[string]SovereigntyTier),
		records: make(map[string][]BitemporalRecord),
	}
}

// Record appends a dual-time memory entry unless the key has been irreversibly forgotten (L2).
func (l *BitemporalLedger) Record(key string, value []byte, validAt, recordedAt time.Time) error {
	if key == "" {
		return fmt.Errorf("ERR_EMPTY_KEY")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tiers[key] == TierForgottenL2 {
		return fmt.Errorf("ERR_FORGOTTEN_L2:%s", key)
	}
	if _, ok := l.tiers[key]; !ok {
		l.tiers[key] = TierActive
	}
	cp := append([]byte(nil), value...)
	l.records[key] = append(l.records[key], BitemporalRecord{
		Key:        key,
		Value:      cp,
		ValidAt:    validAt,
		RecordedAt: recordedAt,
	})
	return nil
}

// SetTier updates the revocation authority tier. TierForgottenL2 is strictly monotonic (irreversible)
// and immediately scrubs in-memory payloads so forgotten bytes cannot be read back.
func (l *BitemporalLedger) SetTier(key string, tier SovereigntyTier) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tiers[key] == TierForgottenL2 && tier != TierForgottenL2 {
		return fmt.Errorf("ERR_FORGOTTEN_L2_IRREVERSIBLE:%s", key)
	}
	l.tiers[key] = tier
	if tier == TierForgottenL2 {
		delete(l.records, key)
	}
	return nil
}

// QueryAsOf checks the revocation authority FIRST (fail-closed for L0/L1/L2) before
// resolving the latest record valid at `asOfValid` and known by `asOfRecorded`.
func (l *BitemporalLedger) QueryAsOf(key string, asOfValid, asOfRecorded time.Time) (BitemporalRecord, bool, SovereigntyTier) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	tier := l.tiers[key]
	if tier == "" {
		return BitemporalRecord{}, false, TierActive
	}
	if tier != TierActive {
		return BitemporalRecord{}, false, tier
	}
	var best BitemporalRecord
	found := false
	for _, r := range l.records[key] {
		if r.ValidAt.After(asOfValid) || r.RecordedAt.After(asOfRecorded) {
			continue
		}
		if !found || r.RecordedAt.After(best.RecordedAt) || (r.RecordedAt.Equal(best.RecordedAt) && r.ValidAt.After(best.ValidAt)) {
			best = r
			found = true
		}
	}
	return best, found, TierActive
}

// MemoryDecayWeight computes natural half-life salience in (0, 1] (default 45 days = 1080h).
func MemoryDecayWeight(age, halfLife time.Duration) float64 {
	if age <= 0 {
		return 1.0
	}
	if halfLife <= 0 {
		halfLife = 45 * 24 * time.Hour
	}
	return math.Pow(0.5, float64(age)/float64(halfLife))
}
