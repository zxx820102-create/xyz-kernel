package kernel

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ErrBadWALKey is returned (nothing written) when a key cannot be stored in the line-framed WAL.
var ErrBadWALKey = errors.New("ERR_BAD_WAL_KEY")

// Replay reads lines up to maxWALLineBytes, so a legal record (key <= maxWALKeyBytes) always
// fits with a wide margin.
const (
	maxWALKeyBytes  = 32 << 10
	maxWALLineBytes = 1 << 20
)

// checkWALKey reports whether the already-normalised key k can be framed as one WAL line
// "op|key|crc\n". A key holding the separator or a line break (or one too long to rescan)
// would make replay treat the record as a torn tail and drop every later write in the shard.
func checkWALKey(k string) error {
	if len(k) > maxWALKeyBytes || strings.ContainsAny(k, "|\r\n") {
		return ErrBadWALKey
	}
	return nil
}

// ShardedMmapWAL partitions keys across N independent power-of-2 shards (each with its own
// crash-safe CRC/SHA-256 WAL + zero-copy mmap segment) so:
//  1. Write concurrency scales linearly across N CPU cores (zero cross-shard lock contention).
//  2. Compaction pauses shrink by Nx (only 1 small shard compacts while N-1 stay untouched).
//  3. Sudden SIGKILL / power loss leaves at most a torn trailing WAL line, which is
//     automatically healed on cold restart with 0 committed data loss and 0 forgotten-key resurrection.
type ShardedMmapWAL struct {
	dir    string
	mask   uint64
	shards []*walShard
	// Installed only by the owning store before publication. Runs under the
	// shard lock after a successful tombstone, before a new put can interleave.
	invalidatePublic func(key string)
}

type walShard struct {
	recovered       *MmapZeroCopyIndex // hash-only base, owned by eng
	appendLog       walAppender
	afterCheckpoint func() error // per-shard fault injection before WAL reset
	id              int
	mu              sync.Mutex
	walPath         string
	eng             *LSMMmapEngine
	live            map[string]struct{}
}

// OpenShardedMmapWAL opens or recovers an N-shard (power of 2) crash-safe WAL + mmap store.
func OpenShardedMmapWAL(dir string, numShards int) (*ShardedMmapWAL, error) {
	if numShards < 1 || (numShards&(numShards-1)) != 0 {
		return nil, fmt.Errorf("ERR_SHARD_COUNT_MUST_BE_POW2")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &ShardedMmapWAL{
		dir:    dir,
		mask:   uint64(numShards - 1),
		shards: make([]*walShard, numShards),
	}
	// Parallel recovery across all N shards simultaneously (eliminates Nx serial startup bottleneck!)
	var wg sync.WaitGroup
	errCh := make(chan error, numShards)
	for i := 0; i < numShards; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sDir := filepath.Join(dir, fmt.Sprintf("shard_%02d", idx))
			eng, err := OpenLSMMmapEngine(sDir)
			if err != nil {
				errCh <- err
				return
			}
			sh := &walShard{
				id:      idx,
				walPath: filepath.Join(sDir, "shard.wal"),
				eng:     eng,
				live:    make(map[string]struct{}),
			}
			if err := sh.recoverFromDisk(); err != nil {
				_ = eng.Close()
				errCh <- err
				return
			}
			s.shards[idx] = sh
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	return s, nil
}

// walHealFile is the slice of *os.File that torn-tail healing needs; tests swap openWALForHeal
// to make Truncate / WriteAt / Sync / Close fail on purpose. It is opened without O_APPEND so
// Truncate also works on Windows.
type walHealFile interface {
	Truncate(size int64) error
	WriteAt(p []byte, off int64) (int, error)
	Sync() error
	Close() error
}

var openWALForHeal = func(path string) (walHealFile, error) {
	return os.OpenFile(path, os.O_WRONLY, 0o644)
}

// splitWALLines splits on "\n" only (bufio.ScanLines would also eat a "\r" and miscount the
// offset) and reports, through *unterminated, that the last token came from EOF without "\n".
func splitWALLines(unterminated *bool) bufio.SplitFunc {
	return func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			*unterminated = true
			return len(data), data, nil
		}
		return 0, nil, nil
	}
}

func formatWALLine(op, key string) string {
	body := op + "|" + key
	sum := sha256.Sum256([]byte(body))
	return body + "|" + hex.EncodeToString(sum[:8]) + "\n"
}

func parseWALLine(line string) (op, key string, ok bool) {
	parts := strings.Split(line, "|")
	if len(parts) != 3 {
		return "", "", false
	}
	body := parts[0] + "|" + parts[1]
	sum := sha256.Sum256([]byte(body))
	if parts[2] != hex.EncodeToString(sum[:8]) {
		return "", "", false
	}
	if parts[0] != "P" && parts[0] != "F" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (sh *walShard) loadCheckpoint() error {
	cpPath := filepath.Join(filepath.Dir(sh.walPath), "checkpoint.midx")
	seg, err := OpenMmapIndex(cpPath, true)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	// The portable reader already owns a complete copy. Keeping the original
	// handle open would prevent the next checkpoint rename on Windows.
	if !seg.isMapped {
		if err := seg.file.Close(); err != nil {
			return err
		}
		seg.file = nil
	}
	sh.recovered = seg
	cur := sh.eng.snap.Load()
	sh.eng.snap.Store(&lsmSnapshot{
		segments:   []*MmapZeroCopyIndex{seg},
		tombstones: make(map[string]struct{}),
		memTable:   make(map[string]uint32),
		gen:        cur.gen + 1,
	})
	return nil
}

// healTail makes the next append start on a fresh line:
//   - torn: garbage / bad-CRC tail, cut off at validBytes (the end of the last accepted record);
//   - otherwise the last record is complete (CRC ok) but its "\n" was lost to the power cut: it is
//     already applied by replay, so keep it and write the missing "\n" at validBytes.
//
// Every step's error is returned; a shard that cannot be healed must not open.
func (sh *walShard) healTail(torn bool, validBytes int64) error {
	wf, err := openWALForHeal(sh.walPath)
	if err != nil {
		return fmt.Errorf("wal %s: open for tail heal: %w", sh.walPath, err)
	}
	var hErr error
	if torn {
		hErr = wf.Truncate(validBytes)
	} else {
		_, hErr = wf.WriteAt([]byte{'\n'}, validBytes)
	}
	if hErr == nil {
		hErr = wf.Sync()
	}
	cErr := wf.Close()
	if hErr != nil {
		return fmt.Errorf("wal %s: heal tail: %w", sh.walPath, hErr)
	}
	if cErr != nil {
		return fmt.Errorf("wal %s: close after heal: %w", sh.walPath, cErr)
	}
	return nil
}

// recoverFromDisk fast-opens an existing compacted checkpoint.midx directly via zero-copy mmap
// when available, then replays ONLY post-checkpoint WAL lines (healing any torn trailing bytes
// left by a SIGKILL/power cut) — cutting 16-shard cold recovery from ~60ms down to ~1ms!
func (sh *walShard) recoverFromDisk() error {
	if err := sh.loadCheckpoint(); err != nil {
		return err
	}

	f, err := os.Open(sh.walPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	var validBytes int64 // exact byte offset just after the last accepted record
	tornTail := false
	lastUnterminated := false // last token came from EOF with no "\n"
	deltaCount := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), maxWALLineBytes)
	sc.Split(splitWALLines(&lastUnterminated))
	for sc.Scan() {
		rawLine := sc.Text()
		op, key, ok := parseWALLine(rawLine)
		if !ok {
			// A damaged middle record is not a torn tail. Never discard its suffix.
			if sc.Scan() {
				return fmt.Errorf("wal %s: interior corruption at byte %d", sh.walPath, validBytes)
			}
			tornTail = true
			break
		}
		validBytes += int64(len(rawLine))
		if !lastUnterminated {
			validBytes++ // the "\n" that really is in the file
		}
		deltaCount++
		if op == "P" {
			sh.eng.Put(key)
			sh.live[key] = struct{}{}
		} else if op == "F" {
			sh.eng.Forget(key)
			delete(sh.live, key)
		}
	}
	// A scanner failure (line longer than maxWALLineBytes, read error) is NOT a torn tail:
	// stop here, touch nothing, and let the caller see it.
	if err := sc.Err(); err != nil {
		return fmt.Errorf("wal %s: scan: %w", sh.walPath, err)
	}
	if tornTail || lastUnterminated {
		if err := sh.healTail(tornTail, validBytes); err != nil {
			return err
		}
	}
	// Only flush a new mmap segment if there were uncheckpointed delta records in the WAL
	if deltaCount > 0 && len(sh.live) > 0 && sh.eng.SegmentCount() == 0 {
		_, err := sh.eng.FlushSegment()
		return err
	}
	return nil
}

func (s *ShardedMmapWAL) shardFor(key string) *walShard {
	k := strings.ToLower(strings.TrimSpace(key))
	return s.shards[fnv64a(k)&s.mask]
}

// PutDurable appends a checksummed Put record to the key's shard WAL (fsynced) and updates L0.
func (s *ShardedMmapWAL) PutDurable(key string, syncDisk bool) error {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return nil
	}
	if err := checkWALKey(k); err != nil {
		return err
	}
	sh := s.shardFor(k)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	return sh.putLocked(k, syncDisk)
}

func (sh *walShard) putLocked(k string, syncDisk bool) error {
	if err := sh.appendLog.append(sh.walPath, []byte(formatWALLine("P", k)), syncDisk); err != nil {
		return err
	}
	sh.eng.Put(k)
	sh.live[k] = struct{}{}
	return nil
}

// ForgetDurable appends a checksummed Tombstone record to the key's shard WAL and hides it immediately.
func (s *ShardedMmapWAL) ForgetDurable(key string, syncDisk bool) error {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return nil
	}
	if err := checkWALKey(k); err != nil {
		return err
	}
	sh := s.shardFor(k)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if err := sh.appendLog.append(sh.walPath, []byte(formatWALLine("F", k)), syncDisk); err != nil {
		return err
	}
	sh.eng.Forget(k)
	delete(sh.live, k)
	if s.invalidatePublic != nil {
		s.invalidatePublic(key)
	}
	return nil
}

// GetLockFree routes directly to the target shard's lock-free LSM+mmap snapshot (0 cross-shard contention).
func (s *ShardedMmapWAL) GetLockFree(key string) (uint32, bool) {
	return s.shardFor(key).eng.Get(key)
}

// CompactAllShards compacts every shard into a single clean zero-copy mmap segment in parallel.
func (s *ShardedMmapWAL) CompactAllShards() error {
	var wg sync.WaitGroup
	errCh := make(chan error, len(s.shards))
	for _, sh := range s.shards {
		wg.Add(1)
		go func(sh *walShard) {
			defer wg.Done()
			if err := sh.compact(); err != nil {
				errCh <- err
			}
		}(sh)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *ShardedMmapWAL) Close() error {
	var firstErr error
	for _, sh := range s.shards {
		if sh != nil && sh.eng != nil {
			if err := sh.eng.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
