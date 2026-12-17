package kernel

import "testing"

func TestRecursiveBillionWhysInquiryTree(t *testing.T) {
	tree := NewRecursiveWhyTree()
	if _, err := tree.AskWhy("", "", "ans", "imp", "fals", "a"); err == nil {
		t.Fatalf("expected ERR_WHY_MISSING_REQUIRED_FIELDS")
	}
	w0, err := tree.AskWhy("", "Why do people feel lonely despite hyper-connected apps?",
		"Feed algorithms optimize attention extraction rather than reciprocal care.",
		"Replace attention feeds with two-step co-signed mutual aid.",
		"Users report equal or higher loneliness in A/B trials.", "researcher-1")
	if err != nil || w0.Depth != 0 {
		t.Fatalf("AskWhy root failed: err=%v", err)
	}
	w1, err := tree.AskWhy(w0.ID, "Why do algorithms extract attention instead of nurturing care?",
		"Ad-revenue business models monetize dwell time and outrage.",
		"Use 0%-cut community commons + Quadratic Funding.",
		"Zero-cut commons fail to sustain local servers.", "researcher-2")
	if err != nil || w1.Depth != 1 {
		t.Fatalf("AskWhy depth 1 failed: err=%v", err)
	}
	w2, err := tree.AskWhy(w1.ID, "Why does human civilization need a sovereign memory bedrock?",
		"So dignity, love, and verifiable truth belong to people, never rented from monopolies.",
		"Ship zero-dependency .xyz v2.0 + offline-first P2P nodes.",
		"Centralized silos outperform sovereign nodes on safety & longevity.", "researcher-3")
	if err != nil || w2.Depth != 2 {
		t.Fatalf("AskWhy depth 2 failed: err=%v", err)
	}
	chain, err := tree.TraceToRoot(w2.ID)
	if err != nil || len(chain) != 3 || chain[2].ID != w0.ID {
		t.Fatalf("TraceToRoot failed: len=%d err=%v", len(chain), err)
	}
	t.Logf("RECURSIVE BILLION WHYS TREE: depth=0->1->2 traced (%d nodes) | root=%s", len(chain), w0.ID)
}
