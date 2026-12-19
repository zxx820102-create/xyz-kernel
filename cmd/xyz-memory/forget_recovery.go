package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const forgetPlanFile = "publish.xyze"

// A sealed plan is the commit point. It contains only file names and digests
// of the old and new files, never an ID or the text of a forgotten record.
type forgetMove struct {
	Name   string
	Before string
	After  string
}

func forgetFileHash(path string) (string, error) {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return "", nil
	}
	if !privateFile(path, maxCapsule) {
		return "", errPrivate
	}
	f, err := os.Open(path)
	if err != nil {
		return "", errPrivate
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", errPrivate
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func prepareForgetPlan(stage string, key [32]byte, paths []string) ([]forgetMove, error) {
	moves := make([]forgetMove, 0, len(paths))
	for _, p := range paths {
		name := filepath.Base(p)
		before, err := forgetFileHash(p)
		if err != nil {
			return nil, err
		}
		after, err := forgetFileHash(filepath.Join(stage, name))
		if err != nil || after == "" {
			return nil, errPrivate
		}
		moves = append(moves, forgetMove{name, before, after})
	}
	raw, err := json.Marshal(moves)
	if err != nil {
		return nil, errPublish
	}
	if err := seal(filepath.Join(stage, forgetPlanFile), key, raw); err != nil {
		return nil, err
	}
	return moves, nil
}

func forgetVolumeName(name string) bool {
	return strings.HasPrefix(name, "vol-") && strings.HasSuffix(name, ".xyze") && filepath.Base(name) == name
}

// Never put an older snapshot back over a newer live volume. Either the
// destination still matches the plan, or its replacement is already there.
func publishForgetPlan(dir, stage string, key [32]byte, moves []forgetMove) error {
	defer defaultVaultCache.invalidate(dir, key)
	for _, m := range moves {
		if !forgetVolumeName(m.Name) && m.Name != forgetReceiptFile {
			return errPrivate
		}
		dst := filepath.Join(dir, m.Name)
		now, err := forgetFileHash(dst)
		if err != nil || m.After == "" {
			return errForgetCommit
		}
		if now == m.After {
			continue
		}
		src := filepath.Join(stage, m.Name)
		after, err := forgetFileHash(src)
		if err != nil || now != m.Before || after != m.After {
			return errForgetCommit
		}
		if os.Rename(src, dst) != nil {
			return errForgetCommit
		}
	}
	if err := syncVaultDir(dir); err != nil {
		return err
	}
	if os.RemoveAll(stage) != nil {
		return errForgetCommit
	}
	return syncVaultDir(dir)
}

// Only reclaim our own private scratch layout after acquiring the OS lock.
// Unexpected files and symlinks must never be recursively discarded.
func checkForgetStage(stage string) error {
	fi, err := os.Lstat(stage)
	if err != nil || !fi.IsDir() {
		return errPrivate
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return errPrivate
	}
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() && strings.HasPrefix(n, ".xyz-memory-") {
			continue
		}
		if !e.Type().IsRegular() {
			return errPrivate
		}
		if n == forgetPlanFile || n == forgetReceiptFile || forgetVolumeName(n) || strings.HasPrefix(n, "."+forgetReceiptFile+".tmp-") {
			continue
		}
		return errPrivate
	}
	return nil
}

func recoverForget(dir, stage string, key [32]byte) error {
	if _, err := os.Lstat(stage); os.IsNotExist(err) {
		return nil
	}
	if err := checkForgetStage(stage); err != nil {
		return err
	}
	path := filepath.Join(stage, forgetPlanFile)
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		// No publication started. Re-read live volumes on this confirmed call.
		if os.RemoveAll(stage) != nil {
			return errForgetCommit
		}
		return nil
	}
	raw, err := openMemory(path, key)
	var moves []forgetMove
	if err != nil || json.Unmarshal(raw, &moves) != nil || len(moves) == 0 {
		return errPrivate
	}
	return publishForgetPlan(dir, stage, key, moves)
}
