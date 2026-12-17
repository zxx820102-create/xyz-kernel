package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// CosmicSpacetimeNode anchors one collaboratively researched, falsifiable unit of 13.8-billion-year
// cosmic causal transmission (from Big Bang -> Stars -> Earth -> DNA -> Civilization -> Future).
type CosmicSpacetimeNode struct {
	NodeHash     string   `json:"node_hash"`
	EpochYearsBP float64  `json:"epoch_years_bp"` // years before present (e.g., 13.8e9 -> 0)
	ScaleX       string   `json:"scale_x"`        // "quantum", "stellar", "planetary", "biological", "civilization"
	Title        string   `json:"title"`
	Falsifier    string   `json:"falsifier"`     // mandatory scientific falsifiability check
	ParentHashes []string `json:"parent_hashes"` // causal transmission links from earlier epochs
	AuthorID     string   `json:"author_id"`
	Verifiers    []string `json:"verifiers"` // independent non-author verifiers
}

// CosmicCommonsDAG is the shared 13.8B-year causal knowledge graph that anyone on Earth can extend
// and earn retroactive Care Flow credits for when independent peers verify their contribution.
type CosmicCommonsDAG struct {
	Nodes map[string]*CosmicSpacetimeNode
}

func NewCosmicCommonsDAG() *CosmicCommonsDAG {
	return &CosmicCommonsDAG{Nodes: make(map[string]*CosmicSpacetimeNode)}
}

func (g *CosmicCommonsDAG) AddNode(epochBP float64, scaleX, title, falsifier, authorID string, parents []string) (*CosmicSpacetimeNode, error) {
	if title == "" || falsifier == "" || authorID == "" {
		return nil, fmt.Errorf("ERR_COSMIC_NODE_REQUIRES_TITLE_FALSIFIER_AUTHOR")
	}
	for _, p := range parents {
		if _, ok := g.Nodes[p]; !ok {
			return nil, fmt.Errorf("ERR_COSMIC_MISSING_CAUSAL_PARENT:%s", p)
		}
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("xyz-cosmic-13.8Ga|%.2f|%s|%s|%s|%s", epochBP, scaleX, title, falsifier, authorID)))
	h := hex.EncodeToString(sum[:12])
	nd := &CosmicSpacetimeNode{
		NodeHash:     h,
		EpochYearsBP: epochBP,
		ScaleX:       scaleX,
		Title:        title,
		Falsifier:    falsifier,
		ParentHashes: append([]string(nil), parents...),
		AuthorID:     authorID,
	}
	g.Nodes[h] = nd
	return nd, nil
}

// VerifyNode records an independent non-author verification (rejecting self-verification!)
// and returns the newly earned retroactive care flow reward for the node's author.
func (g *CosmicCommonsDAG) VerifyNode(nodeHash, verifierID string) (reward float64, err error) {
	nd, ok := g.Nodes[nodeHash]
	if !ok {
		return 0, fmt.Errorf("ERR_COSMIC_NODE_NOT_FOUND:%s", nodeHash)
	}
	if verifierID == "" || verifierID == nd.AuthorID {
		return 0, fmt.Errorf("ERR_COSMIC_SELF_VERIFY_FORBIDDEN")
	}
	for _, v := range nd.Verifiers {
		if v == verifierID {
			return 0, fmt.Errorf("ERR_COSMIC_DUPLICATE_VERIFIER")
		}
	}
	nd.Verifiers = append(nd.Verifiers, verifierID)
	// Sublinear retroactive care reward grows with independent verifications
	return math.Sqrt(float64(len(nd.Verifiers))), nil
}
