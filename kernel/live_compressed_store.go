package kernel

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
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
	mu      sync.Mutex
	walPath string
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
	// Replay all shards in parallel to reconstruct compressed blobs & DAG nodes from disk
	var wg sync.WaitGroup
	var mu sync.Mutex
	var records []compWALRecord
	for i := 0; i < numShards; i++ {
		wg.Add(1)
		go func(sh *compShard) {
			defer wg.Done()
			f, err := os.Open(sh.walPath)
			if err != nil {
				return
			}
			defer f.Close()
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
			var local []compWALRecord
			for sc.Scan() {
				var rec compWALRecord
				if json.Unmarshal(sc.Bytes(), &rec) == nil && rec.Node.NodeID != "" {
					local = append(local, rec)
				}
			}
			mu.Lock()
			records = append(records, local...)
			mu.Unlock()
		}(st.shards[i])
	}
	wg.Wait()

	for _, rec := range records {
		wireBytes, err := base64.StdEncoding.DecodeString(rec.WireB64)
		if err != nil {
			continue
		}
		sb := StoredBlob{
			RawSHA256:  rec.Node.Payload,
			RawSize:    rec.RawSize,
			WireSize:   len(wireBytes),
			Compressed: rec.Compressed,
			WireData:   wireBytes,
		}
		st.mesh.mu.Lock()
		if _, exists := st.mesh.blobs[sb.RawSHA256]; !exists {
			st.mesh.blobs[sb.RawSHA256] = sb
			st.mesh.totalRawB += int64(sb.RawSize)
			st.mesh.totalWireB += int64(sb.WireSize)
		}
		st.mesh.nodes[rec.Node.NodeID] = rec.Node
		st.mesh.mu.Unlock()
	}
	return st, nil
}

// PutNodeDurable compresses payload ONCE at write time, persists the already-compressed record
// to its deterministic shard WAL (16-way parallel write), and indexes it in the live Merkle DAG.
func (s *LiveCompressedShardedStore) PutNodeDurable(kind, author string, parents []string, payloadRaw []byte, links map[string]string) (DAGMeshNode, error) {
	node, err := s.mesh.AddMeshNode(kind, author, parents, payloadRaw, links)
	if err != nil {
		return DAGMeshNode{}, err
	}
	sb, _ := s.mesh.GetWireReadyBlob(node.Payload)
	sh := s.shards[fnv64a(node.NodeID)&s.mask]
	rec := compWALRecord{
		Node:       node,
		Compressed: sb.Compressed,
		RawSize:    sb.RawSize,
		WireB64:    base64.StdEncoding.EncodeToString(sb.WireData),
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return node, err
	}
	sh.mu.Lock()
	defer sh.mu.Unlock()
	f, err := os.OpenFile(sh.walPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return node, err
	}
	_, wErr := f.Write(append(line, '\n'))
	cErr := f.Close()
	if wErr != nil {
		return node, wErr
	}
	return node, cErr
}
