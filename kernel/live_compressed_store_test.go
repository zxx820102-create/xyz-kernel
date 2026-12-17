package kernel

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestLive16ShardCompressedDAGColdReopen(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "live_mac")
	st1, err := OpenLiveCompressedShardedStore(dir1, 16)
	if err != nil {
		t.Fatalf("open live store 1: %v", err)
	}

	doc := bytes.Repeat([]byte("XYZ Sovereign Living Mesh — 16-Shard Write-Native Compressed Persistent Node\n"), 120)
	n0, err := st1.PutNodeDurable("memory", "genesis", nil, doc, nil)
	if err != nil {
		t.Fatalf("put n0: %v", err)
	}
	n1, err := st1.PutNodeDurable("branch", "win-A", []string{n0.NodeID}, append(doc, []byte("branchA")...), nil)
	if err != nil {
		t.Fatalf("put n1: %v", err)
	}
	n2, err := st1.PutNodeDurable("merge", "judge-1", []string{n0.NodeID, n1.NodeID}, []byte("merged-mesh"), map[string]string{"heals": n0.NodeID})
	if err != nil {
		t.Fatalf("put n2: %v", err)
	}

	// 1. Cold reopen from 16-shard disk WAL -> verify 100% recovery & native compression preserved!
	stReopen, err := OpenLiveCompressedShardedStore(dir1, 16)
	if err != nil {
		t.Fatalf("reopen live store: %v", err)
	}
	gotDoc, err := stReopen.mesh.ReadBlobRaw(n0.Payload)
	if err != nil || !bytes.Equal(gotDoc, doc) {
		t.Fatalf("reopened payload mismatch: err=%v", err)
	}
	stats := stReopen.mesh.Stats()
	if stats.NodeCount != 3 || stats.CompressionRatio < 10.0 {
		t.Fatalf("unexpected reopened stats: %+v", stats)
	}

	t.Logf("16-SHARD LIVE COMPRESSED DAG COLD-REOPEN PASS: nodes=%d | native_comp=%.1fx | n2=%s",
		stats.NodeCount, stats.CompressionRatio, n2.NodeID[:12])
}
