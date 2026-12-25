package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// UnifiedUltimateStore combines three layers:
//  1. 16-Shard Parallel Crash-Safe WAL + Checkpointed Zero-Copy Mmap (sub-millisecond cold start)
//  2. Write-Native Compression (50x+ on structured text; smart bypass on incompressible bytes)
//  3. Golden Encryption Boundary at Rest:
//     - Public records stay open & content-deduplicated
//     - Private records are sealed with per-record AES-256-GCM before touching disk!
type UnifiedUltimateStore struct {
	dir     string
	sharded *ShardedMmapWAL
	mesh    *CompressedDAGMesh

	hebbian   *PredictiveHebbianMemory // Anticipatory predictive-coding hot read cache
	pubMu     sync.RWMutex
	pubIdx    map[string]pubEntry // normalised key -> spelling + RawSHA256 of its blob in mesh
	privMu    sync.RWMutex
	privBlobs map[string][]byte // key -> nonce(12) + AES-256-GCM ciphertext
	privOrder []string          // keys of privBlobs in the order they were first written
	privPath  string
	masterKey [32]byte
	hasKey    bool
}

// pubEntry remembers where a public record's body sits in the compressed mesh.
type pubEntry struct {
	raw string // key spelling as given to PutPublic
	sha string // RawSHA256 of the uncompressed body (CompressedDAGMesh blob id)
}

func normPubKey(k string) string { return strings.ToLower(strings.TrimSpace(k)) }

type privDiskRecord struct {
	Key   string `json:"k"`
	CtB64 string `json:"c"`
}

// OpenUnifiedUltimateStore opens or cold-recovers the unified 16-shard engine.
func OpenUnifiedUltimateStore(dir string, numShards int, masterKey *[32]byte) (*UnifiedUltimateStore, error) {
	sh, err := OpenShardedMmapWAL(filepath.Join(dir, "shards"), numShards)
	if err != nil {
		return nil, err
	}
	u := &UnifiedUltimateStore{
		dir:     dir,
		sharded: sh,
		mesh:    NewCompressedDAGMesh(),

		hebbian:   NewPredictiveHebbianMemory(),
		pubIdx:    make(map[string]pubEntry),
		privBlobs: make(map[string][]byte),
		privPath:  filepath.Join(dir, "private_at_rest.wal"),
	}
	if masterKey != nil {
		u.masterKey = *masterKey
		u.hasKey = true
	}
	// Reload encrypted private blobs from disk (ciphertext only; never decrypted until requested with valid key!)
	if _, stErr := os.Stat(u.privPath); stErr == nil {
		WarnLoosePrivateFile(u.privPath) // WINACL
	}
	// 坏行/读失败不再静默跳过，拒绝启动（只解 base64，不解密）
	err = scanWishLog(u.privPath, func(line string) error {
		var rec privDiskRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return err
		}
		if rec.Key == "" {
			return fmt.Errorf("缺少 k")
		}
		ct, err := base64.StdEncoding.DecodeString(rec.CtB64)
		if err != nil {
			return fmt.Errorf("c 不是合法 base64：%v", err)
		}
		u.keepPrivate(rec.Key, ct)
		return nil
	})
	if err != nil {
		_ = sh.Close()
		return nil, err
	}
	sh.invalidatePublic = u.invalidatePublic
	return u, nil
}

// PutPublic persists key membership only. The caller must maintain and replay
// the public body log (e.g. DistributedWishSea). Private bodies use PutPrivate.
func (u *UnifiedUltimateStore) PutPublic(key string, payload []byte) (string, error) {
	k := normPubKey(key)
	if k == "" {
		return "", ErrBadWALKey
	}
	if err := checkWALKey(k); err != nil {
		return "", err
	}
	sh := u.sharded.shardFor(k)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if err := sh.putLocked(k, true); err != nil {
		return "", err
	}
	return u.cachePublic(key, payload), nil
}

func (u *UnifiedUltimateStore) cachePublic(key string, payload []byte) string {
	sb := u.mesh.PutBlobNativeCompressed(payload)
	k := normPubKey(key)
	u.pubMu.Lock()
	defer u.pubMu.Unlock()
	if u.hebbian != nil {
		u.hebbian.StoreCold(k, payload)
	}
	u.pubIdx[k] = pubEntry{raw: key, sha: sb.RawSHA256}
	return sb.RawSHA256
}

// restorePublic re-fills the in-memory read path (mesh blob, hot/cold cache, key->hash map) for a key
// whose index entry is still live on disk. It writes nothing to disk: it is how a cold restart gets the
// body of a public record back from a log the caller owns (e.g. the public wish log).
func (u *UnifiedUltimateStore) restorePublic(key string, payload []byte) bool {
	k := normPubKey(key)
	sh := u.sharded.shardFor(k)
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if _, live := sh.eng.Get(k); !live {
		return false
	}
	// The owner replay supplied the original spelling for a live checkpoint
	// hash. checkCoverage still guards against incomplete source logs.
	sh.live[k] = struct{}{}
	u.cachePublic(key, payload)
	return true
}

// GetPublic reads a public record through the anticipatory Predictive Hebbian Memory hot path,
// automatically strengthening associative synapses and pre-warming the predicted next key.
//
// The disk index decides first: a key that is no longer live there (forgotten, even in an earlier run)
// is never answered from a cache. When the cache has no copy, the body is inflated from the compressed
// mesh by its SHA-256 and verified before it is returned.
func (u *UnifiedUltimateStore) GetPublic(key string) (val []byte, predictedHot bool, ok bool) {
	if u.hebbian == nil {
		return nil, false, false
	}
	if _, live := u.sharded.GetLockFree(key); !live {
		return nil, false, false
	}
	// Keep a slow mesh read from re-warming a version replaced during inflation.
	u.pubMu.RLock()
	defer u.pubMu.RUnlock()
	key = normPubKey(key)
	if val, hot, ok := u.hebbian.Access(key); ok {
		return append([]byte(nil), val...), hot, true
	}
	e, known := u.pubIdx[key]
	if !known {
		return nil, false, false
	}
	raw, err := u.mesh.ReadBlobRaw(e.sha)
	if err != nil {
		return nil, false, false
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != e.sha {
		return nil, false, false
	}
	u.hebbian.StoreCold(key, raw)
	val, _, ok = u.hebbian.Access(key)
	return append([]byte(nil), val...), false, ok
}

// Forget makes a public record unreadable for good: a tombstone (WAL "F" line) is written first, so the
// key stays gone after a restart; then the hot/cold cache, its synapses and the key->hash map are cleared.
// The body blob stays in the in-memory mesh (content-addressed, may be shared) and dies with the process;
// nothing can reach it any more because the key no longer resolves.
func (u *UnifiedUltimateStore) Forget(key string) error {
	return u.sharded.ForgetDurable(key, true)
}

// invalidatePublic runs in the same shard critical section as the WAL
// tombstone. Never call back into the shard from this hook.
func (u *UnifiedUltimateStore) invalidatePublic(key string) {
	nk := normPubKey(key)
	u.pubMu.Lock()
	e, had := u.pubIdx[nk]
	delete(u.pubIdx, nk)
	u.pubMu.Unlock()
	if u.hebbian != nil {
		u.hebbian.Forget(key)
		u.hebbian.Forget(nk)
		if had {
			u.hebbian.Forget(e.raw)
		}
	}
}

// keepPrivate holds a sealed record in memory. The caller owns privMu (or is still opening the store).
func (u *UnifiedUltimateStore) keepPrivate(key string, sealed []byte) {
	if _, had := u.privBlobs[key]; !had {
		u.privOrder = append(u.privOrder, key)
	}
	u.privBlobs[key] = sealed
}

// PrivateKeys lists the keys of the sealed private records, oldest first. Keys only: nothing is decrypted.
func (u *UnifiedUltimateStore) PrivateKeys() []string {
	u.privMu.RLock()
	defer u.privMu.RUnlock()
	return slices.Clone(u.privOrder)
}

// ForgetPrivate removes a sealed private record for good: the key's lines are dropped from
// private_at_rest.wal (same line format, atomic replace) before it leaves memory.
func (u *UnifiedUltimateStore) ForgetPrivate(key string) error {
	u.privMu.Lock()
	defer u.privMu.Unlock()
	if _, ok := u.privBlobs[key]; !ok {
		return nil
	}
	raw, err := os.ReadFile(u.privPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		var kept strings.Builder
		for _, line := range strings.Split(string(raw), "\n") {
			if line == "" {
				continue
			}
			var rec privDiskRecord
			if json.Unmarshal([]byte(line), &rec) == nil && rec.Key == key {
				continue
			}
			kept.WriteString(line)
			kept.WriteByte('\n')
		}
		tmp := fmt.Sprintf("%s.tmp.%d", u.privPath, os.Getpid())
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		_, wErr := f.WriteString(kept.String())
		if wErr == nil {
			wErr = f.Sync()
		}
		if cErr := f.Close(); wErr == nil {
			wErr = cErr
		}
		if wErr != nil {
			return wErr
		}
		if err := os.Rename(tmp, u.privPath); err != nil {
			return err
		}
	}
	delete(u.privBlobs, key)
	u.privOrder = slices.DeleteFunc(u.privOrder, func(k string) bool { return k == key })
	return nil
}

// PutPrivate encrypts a personal record with AES-256-GCM BEFORE touching disk (obeying the
// Golden Encryption Boundary: personal data NEVER lands in plaintext on disk!).
func (u *UnifiedUltimateStore) PutPrivate(key string, plaintext []byte) (string, error) {
	if !u.hasKey {
		return "", fmt.Errorf("ERR_PRIVATE_WRITE_REQUIRES_MASTER_KEY")
	}
	blk, err := aes.NewCipher(u.masterKey[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	var nonce [12]byte
	if _, err := io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce[:], plaintext, []byte("xyz-priv-rest|"+key))
	sealed := append(nonce[:], ct...)

	line, _ := json.Marshal(privDiskRecord{
		Key:   key,
		CtB64: base64.StdEncoding.EncodeToString(sealed),
	})
	u.privMu.Lock()
	defer u.privMu.Unlock()
	if err := MkdirPrivate(filepath.Dir(u.privPath)); err != nil {
		return "", fmt.Errorf("%w: %w", ErrCarePersist, err)
	}
	_, statErr := os.Lstat(u.privPath)
	if err := appendWishRecord(u.privPath, line, 0600, nil); err != nil {
		return "", err
	}
	if statErr != nil {
		SecurePrivateFile(u.privPath)
	}
	u.keepPrivate(key, sealed)
	sum := sha256.Sum256(sealed)
	return hex.EncodeToString(sum[:8]), nil
}

// GetPrivate decrypts an at-rest private record using the caller's live masterKey (fail-closed on wrong key!).
func (u *UnifiedUltimateStore) GetPrivate(key string) ([]byte, error) {
	if !u.hasKey {
		return nil, fmt.Errorf("ERR_NO_MASTER_KEY")
	}
	u.privMu.RLock()
	sealed, ok := u.privBlobs[key]
	u.privMu.RUnlock()
	if !ok || len(sealed) < 13 {
		return nil, fmt.Errorf("ERR_PRIVATE_KEY_NOT_FOUND:%s", key)
	}
	blk, err := aes.NewCipher(u.masterKey[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, sealed[:12], sealed[12:], []byte("xyz-priv-rest|"+key))
}

// Checkpoint promotes all 16 shards to zero-copy mmap checkpoints for sub-millisecond cold restarts.
// Like a night's sleep it first lets weak Hebbian links fade (decay 0.9 per cycle, drop below 0.05).
func (u *UnifiedUltimateStore) Checkpoint() error {
	if u.hebbian != nil {
		u.hebbian.PruneSleepCycle(0.9, 0.05)
	}
	return u.sharded.CompactAllShards()
}

func (u *UnifiedUltimateStore) Close() error {
	return u.sharded.Close()
}
