package kernel

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestWriteNativeCompressedMerkleDAGMeshAndSmartBypass(t *testing.T) {
	mesh := NewCompressedDAGMesh()

	// 1. Highly compressible structured memory/code -> stored natively compressed at write time!
	doc := bytes.Repeat([]byte("XYZ Living Civilization Memory Node — X:Scale Y:Relation Z:Evolution\n"), 200)
	genesis, err := mesh.AddMeshNode("memory", "genesis", nil, doc, nil)
	if err != nil {
		t.Fatalf("add genesis: %v", err)
	}

	// 2. Two parallel branches diverge from genesis, then converge into a 2-parent merge node
	//    with semantic cross-domain mesh links!
	branchA, err := mesh.AddMeshNode("branch", "agent-A", []string{genesis.NodeID}, doc, nil) // duplicate payload -> 0 extra bytes!
	if err != nil {
		t.Fatalf("add branchA: %v", err)
	}
	branchB, err := mesh.AddMeshNode("branch", "agent-B", []string{genesis.NodeID}, append(doc, []byte("extra-delta")...), nil)
	if err != nil {
		t.Fatalf("add branchB: %v", err)
	}
	mergeNode, err := mesh.AddMeshNode(
		"merge",
		"independent-judge",
		[]string{branchA.NodeID, branchB.NodeID},
		[]byte("converged-v6-state"),
		map[string]string{"heals": genesis.NodeID, "extends": branchB.NodeID},
	)
	if err != nil {
		t.Fatalf("add multi-parent merge: %v", err)
	}
	if len(mergeNode.Parents) != 2 || len(mergeNode.Links) != 2 {
		t.Fatalf("unexpected mesh topology: %+v", mergeNode)
	}

	// 3. Smart incompressible bypass: random cryptographic key bytes MUST be stored raw (Compressed=false, 0 bloat!)
	randBytes := make([]byte, 256)
	_, _ = rand.Read(randBytes)
	sbRand := mesh.PutBlobNativeCompressed(randBytes)
	if sbRand.Compressed || sbRand.WireSize != 256 {
		t.Fatalf("incompressible random data should bypass gzip without bloat: %+v", sbRand)
	}

	// 4. Zero-recompression wire fetch + verified raw inflation
	wireBlob, ok := mesh.GetWireReadyBlob(genesis.Payload)
	if !ok || !wireBlob.Compressed || wireBlob.WireSize >= wireBlob.RawSize/10 {
		t.Fatalf("expected >10x native compression on structured text, got raw=%d wire=%d", wireBlob.RawSize, wireBlob.WireSize)
	}
	inflated, err := mesh.ReadBlobRaw(genesis.Payload)
	if err != nil || !bytes.Equal(inflated, doc) {
		t.Fatalf("inflated payload mismatch: err=%v", err)
	}

	// 5. Missing parent must fail closed
	if _, err := mesh.AddMeshNode("branch", "rogue", []string{"nonexistent-parent"}, []byte("x"), nil); err == nil {
		t.Fatalf("CRITICAL: missing parent was NOT rejected!")
	}

	st := mesh.Stats()
	t.Logf("WRITE-NATIVE COMPRESSED DAG MESH: nodes=%d (multi-parent+links) | unique_blobs=%d | dedup_hits=%d | raw=%dB -> wire=%dB (%.1fx native compression, 0 recompress on export!)",
		st.NodeCount, st.UniqueBlobCount, st.DedupHits, st.TotalRawBytes, st.TotalWireBytes, st.CompressionRatio)
}
