package kernel

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"sync"
)

// StoredBlob holds a content-addressed object stored NATIVELY COMPRESSED at write time.
// Smart incompressible bypass: if gzip does not shrink the payload (e.g. already-encrypted
// ciphertext or random keys), it stores raw bytes with Compressed=false so it NEVER bloats!
// Exporting to .xyz or streaming over XYZ-Net sends `WireData` directly with ZERO re-compression CPU.
type StoredBlob struct {
	RawSHA256  string // SHA-256 of uncompressed logical content (dedup key)
	RawSize    int
	WireSize   int
	Compressed bool
	WireData   []byte // already compressed (or raw if incompressible) — ready for zero-copy transmit!
}

// DAGMeshNode is a first-class node in the XYZ Living Mesh (true multi-parent Merkle DAG):
//   - Supports 0 parents (genesis), 1 parent (branch), or N parents (multi-branch merge / convergence!)
//   - Supports arbitrary named cross-domain mesh edges (`Links`: e.g. "heals" -> hash, "proves" -> hash)
//   - Identified by its unambiguous length-prefixed SHA-256 NodeID.
type DAGMeshNode struct {
	NodeID  string            `json:"node_id"`
	Kind    string            `json:"kind"` // "memory", "branch", "merge", "capability", "proof"
	Author  string            `json:"author"`
	Parents []string          `json:"parents,omitempty"` // 0, 1, or N parent NodeIDs (true mesh DAG!)
	Payload string            `json:"payload"`           // RawSHA256 into CompressedDAGStore
	Links   map[string]string `json:"links,omitempty"`   // named semantic mesh edges -> target NodeID
}

// CompressedDAGMesh combines write-native compression + CAS deduplication + multi-parent Merkle DAG
// so mainlines, parallel branches, and cross-domain knowledge form one compact, self-verifying web.
type CompressedDAGMesh struct {
	mu         sync.RWMutex
	blobs      map[string]StoredBlob
	nodes      map[string]DAGMeshNode
	totalRawB  int64
	totalWireB int64
	dedupHits  int64
}

func NewCompressedDAGMesh() *CompressedDAGMesh {
	return &CompressedDAGMesh{
		blobs: make(map[string]StoredBlob),
		nodes: make(map[string]DAGMeshNode),
	}
}

// PutBlobNativeCompressed compresses ONCE at write time (skipping compression if incompressible)
// and deduplicates by uncompressed SHA-256.
func (m *CompressedDAGMesh) PutBlobNativeCompressed(raw []byte) StoredBlob {
	sum := sha256.Sum256(raw)
	id := hex.EncodeToString(sum[:])

	m.mu.RLock()
	if existing, ok := m.blobs[id]; ok {
		m.mu.RUnlock()
		m.mu.Lock()
		m.dedupHits++
		m.mu.Unlock()
		return existing
	}
	m.mu.RUnlock()

	var sb StoredBlob
	if ShouldBypassCompression(raw) {
		wire := make([]byte, len(raw))
		copy(wire, raw)
		sb = StoredBlob{
			RawSHA256:  id,
			RawSize:    len(raw),
			WireSize:   len(wire),
			Compressed: false,
			WireData:   wire,
		}
	} else {
		var buf bytes.Buffer
		gw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		_, _ = gw.Write(raw)
		_ = gw.Close()
		if buf.Len() < len(raw) {
			wire := make([]byte, buf.Len())
			copy(wire, buf.Bytes())
			sb = StoredBlob{
				RawSHA256:  id,
				RawSize:    len(raw),
				WireSize:   len(wire),
				Compressed: true,
				WireData:   wire,
			}
		} else {
			wire := make([]byte, len(raw))
			copy(wire, raw)
			sb = StoredBlob{
				RawSHA256:  id,
				RawSize:    len(raw),
				WireSize:   len(wire),
				Compressed: false,
				WireData:   wire,
			}
		}
	}

	m.mu.Lock()
	if existing, ok := m.blobs[id]; ok {
		m.dedupHits++
		m.mu.Unlock()
		return existing
	}
	m.blobs[id] = sb
	m.totalRawB += int64(sb.RawSize)
	m.totalWireB += int64(sb.WireSize)
	m.mu.Unlock()
	return sb
}

// ReadBlobRaw transparently inflates a write-native compressed blob and verifies its SHA-256.
func (m *CompressedDAGMesh) ReadBlobRaw(rawSHA string) ([]byte, error) {
	m.mu.RLock()
	sb, ok := m.blobs[rawSHA]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("ERR_BLOB_NOT_FOUND:%s", rawSHA)
	}
	var out []byte
	if sb.Compressed {
		gr, err := gzip.NewReader(bytes.NewReader(sb.WireData))
		if err != nil {
			return nil, err
		}
		out, err = io.ReadAll(io.LimitReader(gr, MaxDecompressedBytes+1))
		_ = gr.Close()
		if err != nil {
			return nil, err
		}
	} else {
		out = make([]byte, len(sb.WireData))
		copy(out, sb.WireData)
	}
	sum := sha256.Sum256(out)
	if hex.EncodeToString(sum[:]) != rawSHA {
		return nil, fmt.Errorf("ERR_BLOB_CORRUPT:%s", rawSHA)
	}
	return out, nil
}

// GetWireReadyBlob returns the ALREADY-COMPRESSED bytes directly for zero-recompression network
// transfer or .xyz capsule emission (0 compression CPU on read/export!).
func (m *CompressedDAGMesh) GetWireReadyBlob(rawSHA string) (StoredBlob, bool) {
	m.mu.RLock()
	sb, ok := m.blobs[rawSHA]
	m.mu.RUnlock()
	return sb, ok
}

// AddMeshNode attaches a multi-parent, semantically-linked node to the Merkle DAG.
// Validates that all referenced parents and payload blobs exist (fail-closed DAG integrity).
func (m *CompressedDAGMesh) AddMeshNode(kind, author string, parents []string, payloadRaw []byte, links map[string]string) (DAGMeshNode, error) {
	sb := m.PutBlobNativeCompressed(payloadRaw)

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, p := range parents {
		if _, ok := m.nodes[p]; !ok {
			return DAGMeshNode{}, fmt.Errorf("ERR_MISSING_PARENT_NODE:%s", p)
		}
	}
	for rel, target := range links {
		if _, ok := m.nodes[target]; !ok {
			return DAGMeshNode{}, fmt.Errorf("ERR_MISSING_LINK_TARGET:%s->%s", rel, target)
		}
	}

	sortedParents := append([]string(nil), parents...)
	sort.Strings(sortedParents)

	h := sha256.New()
	_, _ = h.Write([]byte{0x02}) // RFC-9162 DAG node domain separator
	writeLP(h, "xyz-dag-node-v2")
	writeLP(h, kind)
	writeLP(h, author)
	writeLP(h, sb.RawSHA256)
	for _, p := range sortedParents {
		writeLP(h, p)
	}
	if len(links) > 0 {
		keys := make([]string, 0, len(links))
		for k := range links {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			writeLP(h, k)
			writeLP(h, links[k])
		}
	}
	nodeID := hex.EncodeToString(h.Sum(nil))

	cpLinks := make(map[string]string, len(links))
	for k, v := range links {
		cpLinks[k] = v
	}
	node := DAGMeshNode{
		NodeID:  nodeID,
		Kind:    kind,
		Author:  author,
		Parents: sortedParents,
		Payload: sb.RawSHA256,
		Links:   cpLinks,
	}
	m.nodes[nodeID] = node
	return node, nil
}

// MeshStats reports write-native compression savings and graph topology size.
type MeshStats struct {
	NodeCount        int
	UniqueBlobCount  int
	DedupHits        int64
	TotalRawBytes    int64
	TotalWireBytes   int64
	CompressionRatio float64
}

func (m *CompressedDAGMesh) Stats() MeshStats {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ratio := 1.0
	if m.totalWireB > 0 {
		ratio = float64(m.totalRawB) / float64(m.totalWireB)
	}
	return MeshStats{
		NodeCount:        len(m.nodes),
		UniqueBlobCount:  len(m.blobs),
		DedupHits:        m.dedupHits,
		TotalRawBytes:    m.totalRawB,
		TotalWireBytes:   m.totalWireB,
		CompressionRatio: round4(ratio),
	}
}
