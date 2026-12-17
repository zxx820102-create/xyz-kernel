package kernel

import (
	"testing"
)

func TestCosmic138GaCommonsDAG(t *testing.T) {
	// 13.8B-Year Cosmic Causal Transmission DAG + Retroactive Care Flow Rewards
	dag := NewCosmicCommonsDAG()
	bb, err := dag.AddNode(13.8e9, "quantum", "Big Bang & Primordial Nucleosynthesis", "CMB spectrum contradicts BBN predictions", "physicist-1", nil)
	if err != nil {
		t.Fatalf("AddNode BigBang: %v", err)
	}
	dna, err := dag.AddNode(3.8e9, "biological", "Origin of Self-Replicating Genetic Code", "No plausible prebiotic RNA/metabolism pathway", "biologist-1", []string{bb.NodeHash})
	if err != nil {
		t.Fatalf("AddNode DNA: %v", err)
	}
	// Self-verification MUST be blocked!
	if _, err := dag.VerifyNode(dna.NodeHash, "biologist-1"); err == nil {
		t.Fatalf("expected ERR_COSMIC_SELF_VERIFY_FORBIDDEN")
	}
	r1, err := dag.VerifyNode(dna.NodeHash, "peer-reviewer-A")
	if err != nil || r1 <= 0 {
		t.Fatalf("VerifyNode failed: r1=%.2f err=%v", r1, err)
	}
	r2, err := dag.VerifyNode(dna.NodeHash, "peer-reviewer-B")
	if err != nil || r2 <= r1 {
		t.Fatalf("expected second independent verification to grow retroactive reward: r1=%.2f r2=%.2f", r1, r2)
	}

	t.Logf("13.8Ga COSMIC COMMONS: retro_reward=%.2f", r2)
}
