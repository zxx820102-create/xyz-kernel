package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"unicode/utf8"
)

// WhyNode is one link in the recursive "Billion Whys" (十亿个为什么) inquiry tree:
// every answer naturally opens deeper child "Why?" questions toward root essence
// AND carries a concrete "HowToImprove" proposal + Popperian Falsifier!
type WhyNode struct {
	ID           string   `json:"id"`
	ParentID     string   `json:"parent_id,omitempty"`
	Depth        int      `json:"depth"`
	Question     string   `json:"question"`
	Answer       string   `json:"answer"`
	HowToImprove string   `json:"how_to_improve"`
	Falsifier    string   `json:"falsifier"`
	AuthorID     string   `json:"author_id"`
	Children     []string `json:"children,omitempty"`
}

// RecursiveWhyTree stores a hash-linked recursive inquiry graph tracing any phenomenon
// down to its root essence and upward into actionable improvements.
type RecursiveWhyTree struct {
	Nodes map[string]*WhyNode
}

func NewRecursiveWhyTree() *RecursiveWhyTree {
	return &RecursiveWhyTree{Nodes: make(map[string]*WhyNode)}
}

// AskWhy appends a root (parentID=="") or deeper recursive child WhyNode.
func (t *RecursiveWhyTree) AskWhy(parentID, question, answer, howToImprove, falsifier, authorID string) (*WhyNode, error) {
	if question == "" || answer == "" || falsifier == "" || authorID == "" {
		return nil, fmt.Errorf("ERR_WHY_MISSING_REQUIRED_FIELDS")
	}
	for _, f := range []string{question, answer, howToImprove, falsifier, authorID} {
		if utf8.RuneCountInString(f) > MaxTextRunes {
			return nil, ErrTooLong
		}
	}
	depth := 0
	if parentID != "" {
		parent, ok := t.Nodes[parentID]
		if !ok {
			return nil, fmt.Errorf("ERR_WHY_PARENT_NOT_FOUND:%s", parentID)
		}
		depth = parent.Depth + 1
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("xyz-why-v1|%s|%d|%s|%s", parentID, depth, question, answer)))
	id := hex.EncodeToString(sum[:8])
	// 同一位置同一问同一答：不能覆盖旧节点（覆盖会丢掉它已有的子问题，还会在父节点里记两遍）。
	if _, dup := t.Nodes[id]; dup {
		return nil, fmt.Errorf("ERR_WHY_DUPLICATE:%s", id)
	}
	nd := &WhyNode{
		ID:           id,
		ParentID:     parentID,
		Depth:        depth,
		Question:     question,
		Answer:       answer,
		HowToImprove: howToImprove,
		Falsifier:    falsifier,
		AuthorID:     authorID,
	}
	t.Nodes[id] = nd
	if parentID != "" {
		t.Nodes[parentID].Children = append(t.Nodes[parentID].Children, id)
	}
	return nd, nil
}

// TraceToRoot returns the causal inquiry chain from `nodeID` all the way up to Depth 0.
func (t *RecursiveWhyTree) TraceToRoot(nodeID string) ([]*WhyNode, error) {
	cur, ok := t.Nodes[nodeID]
	if !ok {
		return nil, fmt.Errorf("ERR_WHY_NOT_FOUND:%s", nodeID)
	}
	var chain []*WhyNode
	for cur != nil {
		if len(chain) > len(t.Nodes) {
			return nil, fmt.Errorf("ERR_WHY_CYCLE:%s", nodeID) // 读进来的文件若被改成环，别无限追下去
		}
		chain = append(chain, cur)
		if cur.ParentID == "" {
			break
		}
		cur = t.Nodes[cur.ParentID]
	}
	return chain, nil
}
