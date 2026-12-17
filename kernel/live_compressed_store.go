package kernel

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unicode/utf8"
)

// LiveCompressedShardedStore unifies our 16-shard crash-safe WAL with our Write-Native
// Compressed Multi-Parent Merkle DAG Mesh AND bidirectional .xyz v2.0 Capsule export/import!
// This completely bridges:
//   - Online Mode: 16 parallel shards, write-native compressed blobs, crash-safe WAL recovery
//   - Portable Mode: single-file .xyz v2.0 capsule export & clean-room import on any OS
type LiveCompressedShardedStore struct {
	dir       string
	numShards int
	mask      uint64
	shards    []*compShard
	mesh      *CompressedDAGMesh
}

type compShard struct {
	appendLog walAppender
	mu        sync.Mutex
	walPath   string
}

type compWALRecord struct {
	Node       DAGMeshNode `json:"node"`
	Compressed bool        `json:"compressed"`
	RawSize    int         `json:"raw_size"`
	WireB64    string      `json:"wire_b64"` // stored ALREADY COMPRESSED on disk!
}

// OpenLiveCompressedShardedStore opens or recovers a 16-shard write-native compressed DAG store.
func OpenLiveCompressedShardedStore(dir string, numShards int) (*LiveCompressedShardedStore, error) {
	if numShards < 1 || (numShards&(numShards-1)) != 0 {
		return nil, fmt.Errorf("ERR_SHARD_COUNT_MUST_BE_POW2")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	st := &LiveCompressedShardedStore{
		dir:       dir,
		numShards: numShards,
		mask:      uint64(numShards - 1),
		shards:    make([]*compShard, numShards),
		mesh:      NewCompressedDAGMesh(),
	}
	for i := 0; i < numShards; i++ {
		sDir := filepath.Join(dir, fmt.Sprintf("cshard_%02d", i))
		if err := os.MkdirAll(sDir, 0o755); err != nil {
			return nil, err
		}
		st.shards[i] = &compShard{walPath: filepath.Join(sDir, "dag.wal")}
	}
	// Parallel scan. A failed scan never publishes a partially recovered store.
	var wg sync.WaitGroup
	failures := make([]error, len(st.shards))
	for i, sh := range st.shards {
		wg.Add(1)
		go func(i int, sh *compShard) {
			defer wg.Done()
			failures[i] = st.replay(sh.walPath)
		}(i, sh)
	}
	wg.Wait()
	for _, err := range failures {
		if err != nil {
			return nil, err
		}
	}
	for id, n := range st.mesh.nodes {
		if err := st.mesh.checkRefs(n.Parents, n.Links); err != nil {
			return nil, fmt.Errorf("dag node %s: %w", id, err)
		}
	}
	return st, nil
}

const maxDAGRecord = 8 << 20

func (s *LiveCompressedShardedStore) replay(path string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), maxDAGRecord)
	unterminated := false
	sc.Split(splitWALLines(&unterminated))
	line := 0
	for sc.Scan() {
		line++
		if unterminated {
			return fmt.Errorf("%s:%d: incomplete DAG record", path, line)
		}
		if err := s.replayRecord(sc.Bytes()); err != nil {
			return fmt.Errorf("%s:%d: %w", path, line, err)
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("%s:%d: %w", path, line+1, err)
	}
	return nil
}

func (s *LiveCompressedShardedStore) replayRecord(raw []byte) error {
	var rec compWALRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return err
	}
	n := rec.Node
	if rec.RawSize < 0 || rec.RawSize > MaxDecompressedBytes {
		return fmt.Errorf("invalid blob length")
	}
	wire, err := base64.StdEncoding.DecodeString(rec.WireB64)
	if err != nil {
		return err
	}
	sb := StoredBlob{RawSHA256: n.Payload, RawSize: rec.RawSize, WireSize: len(wire), Compressed: rec.Compressed, WireData: wire}
	if _, err := sb.verifiedRaw(); err != nil {
		return err
	}
	expected := buildMeshNode(n.Kind, n.Author, n.Parents, n.Payload, n.Links)
	if expected.NodeID != n.NodeID {
		return fmt.Errorf("invalid DAG node ID")
	}
	s.mesh.publishNode(expected, sb)
	return nil
}

// PutNodeDurable compresses payload ONCE at write time, persists the already-compressed record
// to its deterministic shard WAL (16-way parallel write), and indexes it in the live Merkle DAG.
func (s *LiveCompressedShardedStore) PutNodeDurable(kind, author string, parents []string, payloadRaw []byte, links map[string]string) (DAGMeshNode, error) {
	if len(payloadRaw) > MaxDecompressedBytes || !utf8.ValidString(kind) || !utf8.ValidString(author) {
		return DAGMeshNode{}, fmt.Errorf("invalid DAG payload or metadata")
	}
	for rel := range links {
		if !utf8.ValidString(rel) {
			return DAGMeshNode{}, fmt.Errorf("invalid DAG relation")
		}
	}
	if err := s.mesh.checkRefs(parents, links); err != nil {
		return DAGMeshNode{}, err
	}
	sb := s.mesh.prepareBlob(payloadRaw)
	node := buildMeshNode(kind, author, parents, sb.RawSHA256, links)
	sh := s.shards[fnv64a(node.NodeID)&s.mask]
	rec := compWALRecord{
		Node:       node,
		Compressed: sb.Compressed,
		RawSize:    sb.RawSize,
		WireB64:    base64.StdEncoding.EncodeToString(sb.WireData),
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return DAGMeshNode{}, err
	}
	if len(line) >= maxDAGRecord {
		return DAGMeshNode{}, fmt.Errorf("DAG record exceeds replay limit")
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if err := sh.appendLog.append(sh.walPath, append(line, '\n'), true); err != nil {
		return DAGMeshNode{}, err
	}
	s.mesh.publishNode(node, sb)
	return node, nil
}
