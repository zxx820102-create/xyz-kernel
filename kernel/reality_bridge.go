package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sync"
	"time"
)

// RealityChannel represents the 7th Permanent Civilization Module (`kernel/reality`):
// The Sensorimotor & Real-World Feedback Bridge connecting the 6 digital modules
// (Genome, Memory, Sovereignty, Connect, Evolution, Commons) to REAL physical & human life!
//
// Supported bridges:
//   - "human_healing": real human breath/calm/sleep/emotional feedback (never faked!)
//   - "embodied_robot": ROS2 / LeRobot / physical actuator sensor-action-outcome receipts
//   - "host_hardware": real CPU/SSD/network telemetry
type RealityObservation struct {
	ObsID        string    `json:"obs_id"`
	Channel      string    `json:"channel"`       // "human_healing", "embodied_robot", "host_hardware"
	ActorID      string    `json:"actor_id"`      // real human or physical sensor ID
	ClaimID      string    `json:"claim_id"`      // linked claim in WisdomEvidenceGraph
	OutcomeDelta float64   `json:"outcome_delta"` // >0 improved real life, <=0 no help or harm!
	Note         string    `json:"note"`
	ObservedAt   time.Time `json:"observed_at"`
	ReceiptHash  string    `json:"receipt_hash"`
}

// RealityBridge ingests verified real-world observations and feeds them back into the
// WisdomEvidenceGraph (positive real-world outcome strengthens replication; negative real-world
// harm/failure triggers automatic falsification & downstream truth-maintenance!).
type RealityBridge struct {
	mu       sync.Mutex
	seen     map[string]RealityObservation
	graph    *WisdomEvidenceGraph
	receipts []RealityObservation
}

func NewRealityBridge(graph *WisdomEvidenceGraph) *RealityBridge {
	return &RealityBridge{graph: graph}
}

// RecordRealOutcome binds a physical/human observation to a civilization claim:
//   - outcomeDelta > 0  -> records a report by a declared actor (not proof of independence)
//   - outcomeDelta < 0  -> triggers automatic falsification & flags dependent downstream claims!
func (rb *RealityBridge) RecordRealOutcome(channel, actorID, claimID string, outcomeDelta float64, note string, now time.Time) (RealityObservation, int, error) {
	if channel == "" || actorID == "" || claimID == "" || math.IsNaN(outcomeDelta) || math.IsInf(outcomeDelta, 0) {
		return RealityObservation{}, 0, fmt.Errorf("ERR_INVALID_REALITY_OBS")
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("xyz-reality-v1|%s|%s|%s|%.4f|%d", channel, actorID, claimID, outcomeDelta, now.UnixNano())))
	obs := RealityObservation{
		ObsID:        hex.EncodeToString(sum[:8]),
		Channel:      channel,
		ActorID:      actorID,
		ClaimID:      claimID,
		OutcomeDelta: outcomeDelta,
		Note:         note,
		ObservedAt:   now,
		ReceiptHash:  hex.EncodeToString(sum[:]),
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()
	if rb.seen == nil {
		rb.seen = make(map[string]RealityObservation)
	}
	if prev, ok := rb.seen[obs.ReceiptHash]; ok {
		if prev.Channel != channel || prev.ActorID != actorID || prev.ClaimID != claimID || prev.OutcomeDelta != outcomeDelta || prev.Note != note || !prev.ObservedAt.Equal(now) {
			return obs, 0, fmt.Errorf("ERR_RECEIPT_CONFLICT")
		}
		return prev, 0, nil
	}

	flagged := 0
	if rb.graph != nil {
		if outcomeDelta > 0 {
			if _, err := rb.graph.recordReporter(claimID, actorID); err != nil {
				return obs, 0, err
			}
		} else if outcomeDelta < 0 {
			f, err := rb.graph.FalsifyWithCounterexample(claimID, "real_world_negative_outcome:"+note)
			if err != nil {
				return obs, 0, err
			}
			flagged = f
		}
	}
	rb.seen[obs.ReceiptHash] = obs
	rb.receipts = append(rb.receipts, obs)
	return obs, flagged, nil
}
