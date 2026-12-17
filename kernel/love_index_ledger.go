package kernel

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// LoveEventKind distinguishes verified positive care flows from honest negative reality shocks
// (e.g., war, humanitarian crisis, ecological harm) so the Love & Healing Index (LHI) reflects
// real planetary conditions rather than fake upward-only vanity metrics.
type LoveEventKind string

const (
	EventVerifiedCare   LoveEventKind = "verified_care"   // co-signed by independent giver + recipient (+Delta)
	EventCrisisShock    LoveEventKind = "crisis_shock"    // witness-verified real-world harm/war/disaster (-Delta)
	EventHealingOutcome LoveEventKind = "healing_outcome" // real-world verified recovery/reconciliation (+Delta)
)

// SignedLoveEvent is one cryptographically attested unit of human/planetary care or crisis shock.
// Anti-Goodhart invariant:
//   - Non-tradable (cannot be bought or mined).
//   - Positive care MUST be co-signed by BOTH Giver and an independent Recipient (Giver != Recipient).
//   - Magnitude is bounded in (0, 10] and weighted by CalibrationWeight (0..1) from reality verification.
type SignedLoveEvent struct {
	EventID           string        `json:"event_id"`
	BucketID          int64         `json:"bucket_id"` // e.g., UTC day or hour candle index
	Kind              LoveEventKind `json:"kind"`
	GiverID           string        `json:"giver_id"`
	RecipientID       string        `json:"recipient_id"`
	Magnitude         float64       `json:"magnitude"`          // positive scalar in (0, 10]
	CalibrationWeight float64       `json:"calibration_weight"` // 0..1 confidence from real-world verification
	Note              string        `json:"note"`
	GiverSigHex       string        `json:"giver_sig_hex"`
	RecipientSigHex   string        `json:"recipient_sig_hex"`
}

func loveEventPayload(bucketID int64, kind LoveEventKind, giver, recipient string, mag, cal float64, note string) []byte {
	return []byte(fmt.Sprintf("xyz-lhi-v1|%d|%s|%s|%s|%.4f|%.4f|%s", bucketID, kind, giver, recipient, mag, cal, note))
}

// CreateCoSignedLoveEvent creates an Ed25519 co-signed care or crisis event.
func CreateCoSignedLoveEvent(
	bucketID int64,
	kind LoveEventKind,
	giverID string, giverPriv ed25519.PrivateKey,
	recipientID string, recipientPriv ed25519.PrivateKey,
	magnitude, calibrationWeight float64,
	note string,
) (SignedLoveEvent, error) {
	if giverID == "" || recipientID == "" || giverID == recipientID {
		return SignedLoveEvent{}, fmt.Errorf("ERR_LHI_SELF_AWARD_FORBIDDEN")
	}
	if magnitude <= 0 || magnitude > 10.0 || calibrationWeight <= 0 || calibrationWeight > 1.0 {
		return SignedLoveEvent{}, fmt.Errorf("ERR_LHI_INVALID_BOUNDS")
	}
	msg := loveEventPayload(bucketID, kind, giverID, recipientID, magnitude, calibrationWeight, note)
	idSum := sha256.Sum256(msg)
	gSig := ed25519.Sign(giverPriv, msg)
	rSig := ed25519.Sign(recipientPriv, msg)
	return SignedLoveEvent{
		EventID:           hex.EncodeToString(idSum[:12]),
		BucketID:          bucketID,
		Kind:              kind,
		GiverID:           giverID,
		RecipientID:       recipientID,
		Magnitude:         magnitude,
		CalibrationWeight: calibrationWeight,
		Note:              note,
		GiverSigHex:       hex.EncodeToString(gSig),
		RecipientSigHex:   hex.EncodeToString(rSig),
	}, nil
}

// LoveCandle is one financial-grade OHLCV K-line bar of the planetary Love & Healing Index (LHI),
// capturing both upward care momentum and honest downward crisis volatility.
type LoveCandle struct {
	BucketID       int64   `json:"bucket_id"`
	Open           float64 `json:"open"`
	High           float64 `json:"high"`
	Low            float64 `json:"low"`
	Close          float64 `json:"close"`
	CareVolume     float64 `json:"care_volume"`
	CrisisVolume   float64 `json:"crisis_volume"`
	EventCount     int     `json:"event_count"`
	AvgCalibration float64 `json:"avg_calibration"`
}

// LoveIndexLedger maintains the live calibrated Love & Healing Index (base 100.0) and K-line series.
type LoveIndexLedger struct {
	CurrentIndex float64
	PubKeys      map[string]ed25519.PublicKey
	SeenEvents   map[string]bool
	Candles      map[int64]*LoveCandle
	BucketOrder  []int64
}

func NewLoveIndexLedger(initialIndex float64) *LoveIndexLedger {
	if initialIndex <= 0 {
		initialIndex = 100.0
	}
	return &LoveIndexLedger{
		CurrentIndex: initialIndex,
		PubKeys:      make(map[string]ed25519.PublicKey),
		SeenEvents:   make(map[string]bool),
		Candles:      make(map[int64]*LoveCandle),
	}
}

func (l *LoveIndexLedger) RegisterActor(actorID string, pub ed25519.PublicKey) {
	l.PubKeys[actorID] = pub
}

// IngestEvent verifies both Ed25519 co-signatures, blocks self-awarding & replay, updates the
// live calibrated index (with logarithmic diminishing returns per single event to prevent whale pumping),
// and records the exact OHLCV K-line candle for that time bucket.
func (l *LoveIndexLedger) IngestEvent(ev SignedLoveEvent) error {
	if ev.GiverID == ev.RecipientID || ev.GiverID == "" || ev.RecipientID == "" {
		return fmt.Errorf("ERR_LHI_SELF_AWARD_FORBIDDEN")
	}
	if l.SeenEvents[ev.EventID] {
		return fmt.Errorf("ERR_LHI_REPLAY_DETECTED:%s", ev.EventID)
	}
	gPub, okG := l.PubKeys[ev.GiverID]
	rPub, okR := l.PubKeys[ev.RecipientID]
	if !okG || !okR {
		return fmt.Errorf("ERR_LHI_UNREGISTERED_ACTOR")
	}
	gSig, e1 := hex.DecodeString(ev.GiverSigHex)
	rSig, e2 := hex.DecodeString(ev.RecipientSigHex)
	if e1 != nil || e2 != nil || len(gSig) != ed25519.SignatureSize || len(rSig) != ed25519.SignatureSize {
		return fmt.Errorf("ERR_LHI_BAD_SIG")
	}
	msg := loveEventPayload(ev.BucketID, ev.Kind, ev.GiverID, ev.RecipientID, ev.Magnitude, ev.CalibrationWeight, ev.Note)
	if !ed25519.Verify(gPub, msg, gSig) || !ed25519.Verify(rPub, msg, rSig) {
		return fmt.Errorf("ERR_LHI_INVALID_COSIGNATURE")
	}

	// Sublinear log1p impact prevents any single actor from artificially pumping the index!
	delta := math.Log1p(ev.Magnitude) * ev.CalibrationWeight
	if ev.Kind == EventCrisisShock {
		delta = -delta * 1.25 // crises weigh slightly heavier so warning signals are unmistakable
	}

	c, exists := l.Candles[ev.BucketID]
	if !exists {
		c = &LoveCandle{
			BucketID: ev.BucketID,
			Open:     l.CurrentIndex,
			High:     l.CurrentIndex,
			Low:      l.CurrentIndex,
			Close:    l.CurrentIndex,
		}
		l.Candles[ev.BucketID] = c
		l.BucketOrder = append(l.BucketOrder, ev.BucketID)
	}

	l.CurrentIndex += delta
	if l.CurrentIndex < 1.0 {
		l.CurrentIndex = 1.0
	}
	c.Close = l.CurrentIndex
	if l.CurrentIndex > c.High {
		c.High = l.CurrentIndex
	}
	if l.CurrentIndex < c.Low {
		c.Low = l.CurrentIndex
	}
	if ev.Kind == EventCrisisShock {
		c.CrisisVolume += ev.Magnitude
	} else {
		c.CareVolume += ev.Magnitude
	}
	prevTotalCal := c.AvgCalibration * float64(c.EventCount)
	c.EventCount++
	c.AvgCalibration = (prevTotalCal + ev.CalibrationWeight) / float64(c.EventCount)
	l.SeenEvents[ev.EventID] = true
	return nil
}
