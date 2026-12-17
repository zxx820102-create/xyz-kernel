package kernel

import (
	"fmt"
	"testing"
	"time"
)

func TestCoWAgentLayerThousandParallelZeroCopyForksAndFailClosedMerge(t *testing.T) {
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	base.Write("core/engine.go", []byte("package core // shared base v1"))
	base.Write("core/secret.key", []byte("temporary-secret"))

	// 1. Spawn 1,000 isolated zero-copy agent workspaces in microseconds!
	t0 := time.Now()
	const nAgents = 1000
	agents := make([]*CoWLayer, nAgents)
	for i := 0; i < nAgents; i++ {
		agents[i] = base.ForkZeroCopy(fmt.Sprintf("agent-branch-%d", i), fmt.Sprintf("agent-%d", i))
	}
	forkDur := time.Since(t0)

	// Agent 0 edits file A; Agent 1 edits file B + deletes secret.key; neither sees the other's dirty state!
	agents[0].Write("mod/a.go", []byte("package mod // written by agent-0"))
	agents[1].Write("mod/b.go", []byte("package mod // written by agent-1"))
	agents[1].DeleteWhiteout("core/secret.key")

	if _, _, ok := agents[0].Read("mod/b.go"); ok {
		t.Fatalf("isolation breach: agent-0 saw agent-1 uncommitted file")
	}
	if _, _, ok := agents[1].Read("core/secret.key"); ok {
		t.Fatalf("whiteout failed in agent-1")
	}
	if _, _, ok := base.Read("core/secret.key"); !ok {
		t.Fatalf("base mutated by child whiteout!")
	}

	// 2. Non-author merge gate: agent-0 trying to self-approve merge MUST be rejected!
	selfRes := MergeParallelBranches(base, agents[0], agents[1], "agent-0")
	if selfRes.Merged || selfRes.RejectReason != "ERR_NON_AUTHOR_VERIFIER_REQUIRED" {
		t.Fatalf("CRITICAL: author self-merge was not blocked: %+v", selfRes)
	}

	// 3. Independent verifier cleanly merges disjoint edits + whiteout
	okRes := MergeParallelBranches(base, agents[0], agents[1], "independent-judge")
	if !okRes.Merged || len(okRes.MergedPaths) != 3 {
		t.Fatalf("expected clean 3-path merge, got %+v", okRes)
	}
	if _, _, ok := base.Read("core/secret.key"); ok {
		t.Fatalf("whiteout did not propagate on merge")
	}

	// 4. 3-way conflict detection: two agents edit the exact same path differently -> MUST fail closed!
	c1 := base.ForkZeroCopy("conflict-1", "agent-c1")
	c2 := base.ForkZeroCopy("conflict-2", "agent-c2")
	c1.Write("core/engine.go", []byte("version-from-c1"))
	c2.Write("core/engine.go", []byte("version-from-c2"))
	confRes := MergeParallelBranches(base, c1, c2, "independent-judge")
	if confRes.Merged || len(confRes.ConflictPaths) != 1 || confRes.ConflictPaths[0] != "core/engine.go" {
		t.Fatalf("CRITICAL: 3-way conflict was NOT caught fail-closed: %+v", confRes)
	}

	// 5. Instant O(1) rewind restores agent branch cleanly to base
	c1.Rewind()
	got, _, ok := c1.Read("core/engine.go")
	if !ok || string(got) != "package core // shared base v1" {
		t.Fatalf("rewind failed: got=%q ok=%v", string(got), ok)
	}

	t.Logf("COW AGENT LAYERFS+: 1,000 zero-copy workspaces forked in %v (%.1fns/workspace) | unique CAS blobs=%d | non-author gate + 3-way conflict + O(1) rewind PASS",
		forkDur, float64(forkDur.Nanoseconds())/float64(nAgents), store.UniqueBlobs())
}

// 自 cow_agent_layer.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
func (s *ContentBlobStore) UniqueBlobs() int {
	s.mu.RLock()
	n := len(s.blobs)
	s.mu.RUnlock()
	return n
}

// 自 cow_agent_layer.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
// Rewind instantly discards all uncommitted overlay mutations and whiteouts in O(1).
func (l *CoWLayer) Rewind() {
	l.mu.Lock()
	l.overlay = make(map[string]string)
	l.whiteouts = make(map[string]struct{})
	l.mu.Unlock()
}
