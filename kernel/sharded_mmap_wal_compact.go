package kernel

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// A recovered checkpoint stores hashes, not the original key strings.
// CompactAll rebuilds from strings. Never publish a partial replacement
// if the WAL does not account for every old key (including tombstones).
func (sh *walShard) checkCoverage() error {
	if sh.recovered == nil {
		return nil
	}
	covered := make(map[uint64]struct{}, len(sh.live))
	for k := range sh.live {
		covered[fnv64a(k)] = struct{}{}
	}
	for k := range sh.eng.snap.Load().tombstones {
		covered[fnv64a(k)] = struct{}{}
	}
	slots := sh.recovered.data[mmapTableOffset:]
	for len(slots) > 0 {
		hash := binary.LittleEndian.Uint64(slots)
		if _, ok := covered[hash]; hash != 0 && !ok {
			return fmt.Errorf("shard %d: cannot rebuild all checkpoint keys from WAL", sh.id)
		}
		slots = slots[mmapSlotSize:]
	}
	return nil
}

func (sh *walShard) compact() error {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.appendLog.blocked != nil {
		return sh.appendLog.blocked
	}
	if len(sh.live) == 0 {
		return nil
	}
	if err := sh.checkCoverage(); err != nil {
		return err
	}
	keys := make([]string, 0, len(sh.live))
	for k := range sh.live {
		keys = append(keys, k)
	}
	compPath, _, err := sh.eng.CompactAll(keys)
	if err != nil {
		return err
	}
	// The new in-memory snapshot is fully represented by sh.live.
	sh.recovered = nil
	raw, err := os.ReadFile(compPath)
	if err != nil {
		return err
	}
	cpPath := filepath.Join(filepath.Dir(sh.walPath), "checkpoint.midx")
	if err := atomicWriteFile(cpPath, raw, 0644); err != nil {
		return err
	}
	if sh.afterCheckpoint != nil {
		if err := sh.afterCheckpoint(); err != nil {
			return err
		}
	}
	return resetWAL(sh.walPath, (*os.File).Sync)
}

// Truncating the live inode would lose the old bytes on Sync or Close failure.
// CreateTemp opens a new file exclusively in the same directory. Rename is the
// commit point: either WAL is safe to replay over the durable checkpoint.
func resetWAL(path string, syncFile func(*os.File) error) error {
	// Do not bypass a read-only WAL just because the directory is writable.
	current, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if err := current.Close(); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".shard.wal-*")
	if err != nil {
		return err
	}
	err = f.Truncate(0)
	if err == nil {
		err = syncFile(f)
	}
	err = errors.Join(err, f.Close())
	if err == nil {
		err = renameFile(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
