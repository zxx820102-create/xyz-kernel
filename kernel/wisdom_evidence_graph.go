package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
)

// ClaimStatus tracks the living epistemological status of any knowledge/wisdom unit in civilization.
type ClaimStatus string

const (
	ClaimHypothesis ClaimStatus = "hypothesis"
	ClaimVerified   ClaimStatus = "verified"
	ClaimFalsified  ClaimStatus = "falsified"
	ClaimNeedsAudit ClaimStatus = "needs_reverification" // downstream dependency invalidated!
)

// WisdomClaim represents a verifiable unit of human/AI/scientific/healing knowledge anchored
// on X (Scale), Y (Evidence & Dependencies), and Z (Evolution & Falsification):
//   - Every claim MUST declare an explicit Falsifier (what evidence would disprove it).
//   - Independent replications raise Confidence; a verified counterexample immediately marks the
//     claim Falsified AND cascades `ClaimNeedsAudit` to every dependent downstream claim (Truth Maintenance!).
type WisdomClaim struct {
	ID           string      `json:"id"`
	ScaleX       string      `json:"scale_x"` // "quantum", "bio", "human", "society", "planetary", "cosmic"
	Statement    string      `json:"statement"`
	Falsifier    string      `json:"falsifier"`    // Popperian falsifiability requirement (mandatory!)
	DependsOn    []string    `json:"depends_on"`   // upstream claim IDs
	Replications int         `json:"replications"` // independent non-author verifications
	Status       ClaimStatus `json:"status"`
	Confidence   float64     `json:"confidence"` // 0.0..1.0
}

// WisdomEvidenceGraph is a living Truth-Maintenance & Civilization Knowledge Graph.
type WisdomEvidenceGraph struct {
	mu         sync.RWMutex
	claims     map[string]*WisdomClaim
	dependents map[string][]string // upstreamID -> downstream dependent claim IDs
}

func NewWisdomEvidenceGraph() *WisdomEvidenceGraph {
	return &WisdomEvidenceGraph{
		claims:     make(map[string]*WisdomClaim),
		dependents: make(map[string][]string),
	}
}

// AddClaim registers a new falsifiable claim into the civilization graph.
func (g *WisdomEvidenceGraph) AddClaim(scaleX, statement, falsifier string, dependsOn []string) (WisdomClaim, error) {
	if statement == "" || falsifier == "" {
		return WisdomClaim{}, fmt.Errorf("ERR_CLAIM_MUST_HAVE_STATEMENT_AND_FALSIFIER")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, dep := range dependsOn {
		if _, ok := g.claims[dep]; !ok {
			return WisdomClaim{}, fmt.Errorf("ERR_MISSING_UPSTREAM_CLAIM:%s", dep)
		}
	}
	sum := sha256.Sum256([]byte("xyz-claim-v1|" + scaleX + "|" + statement + "|" + falsifier))
	id := hex.EncodeToString(sum[:12])
	c := &WisdomClaim{
		ID:         id,
		ScaleX:     scaleX,
		Statement:  statement,
		Falsifier:  falsifier,
		DependsOn:  append([]string(nil), dependsOn...),
		Status:     ClaimHypothesis,
		Confidence: 0.50,
	}
	g.claims[id] = c
	for _, dep := range dependsOn {
		g.dependents[dep] = append(g.dependents[dep], id)
	}
	return *c, nil
}

// RecordReplication records an independent verification, monotonically strengthening confidence.
func (g *WisdomEvidenceGraph) RecordReplication(claimID string) (WisdomClaim, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	c, ok := g.claims[claimID]
	if !ok {
		return WisdomClaim{}, fmt.Errorf("ERR_CLAIM_NOT_FOUND:%s", claimID)
	}
	if c.Status == ClaimFalsified {
		return *c, fmt.Errorf("ERR_CANNOT_REPLICATE_FALSIFIED_CLAIM")
	}
	c.Replications++
	// Asymptotic confidence approaching 1.0 (never claims absolute 1.0 infallibility!)
	c.Confidence = 1.0 - (0.5 / float64(1+c.Replications))
	if c.Replications >= 2 {
		c.Status = ClaimVerified
	}
	return *c, nil
}

// FalsifyWithCounterexample marks a claim Falsified and AUTOMATICALLY cascades `ClaimNeedsAudit`
// to every downstream claim that depended on it (self-healing Truth Maintenance!).
func (g *WisdomEvidenceGraph) FalsifyWithCounterexample(claimID, counterexample string) (int, error) {
	if counterexample == "" {
		return 0, fmt.Errorf("ERR_EMPTY_COUNTEREXAMPLE")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	c, ok := g.claims[claimID]
	if !ok {
		return 0, fmt.Errorf("ERR_CLAIM_NOT_FOUND:%s", claimID)
	}
	c.Status = ClaimFalsified
	c.Confidence = 0.0

	// BFS cascade to all downstream dependents
	queue := append([]string(nil), g.dependents[claimID]...)
	visited := map[string]bool{claimID: true}
	flagged := 0
	for len(queue) > 0 {
		curID := queue[0]
		queue = queue[1:]
		if visited[curID] {
			continue
		}
		visited[curID] = true
		if depC, ok := g.claims[curID]; ok && depC.Status != ClaimFalsified {
			depC.Status = ClaimNeedsAudit
			depC.Confidence *= 0.25
			flagged++
			queue = append(queue, g.dependents[curID]...)
		}
	}
	return flagged, nil
}
