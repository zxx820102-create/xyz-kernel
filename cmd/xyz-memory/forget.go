package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

var (
	forgetMu        sync.Mutex
	errForgetBusy   = errors.New("vault rewrite already in progress")
	errForgetCommit = errors.New("vault rewrite interrupted. Retry the confirmed operation with the same vault and key. If it still fails, check permissions and .xyz-forget before changing any files")
)

// Scan physical volumes. The search snapshot intentionally coalesces identical
// records, so its single volume name cannot identify every copy of a record.
// The record comes back too, with what every copy knows of it.
func stageForget(dir, stage string, key [32]byte, id string) ([]string, record, error) {
	paths, err := listVaultVolumes(dir)
	if err != nil {
		return nil, nil, errPrivate
	}
	var changed, leftover []string
	var found record
	for _, path := range paths {
		raw, err := openMemory(path, key)
		if err != nil {
			return nil, nil, err
		}
		rows, err := decode(raw)
		if err != nil {
			return nil, nil, err
		}
		idx := slices.IndexFunc(rows, func(r record) bool { return r["id"] == id })
		if len(rows) == 0 {
			leftover = append(leftover, path)
		}
		if idx < 0 {
			continue
		}
		merged, ok := mergeRecords(found, rows[idx])
		if !ok {
			return nil, nil, errDirConflict
		}
		found = merged
		raw, err = encodeRows(slices.Delete(rows, idx, idx+1))
		if err != nil {
			return nil, nil, err
		}
		// seal writes only ciphertext, using a fresh nonce, then reopens and
		// byte-checks the result before publishing it in the private staging area.
		if err := seal(filepath.Join(stage, filepath.Base(path)), key, raw); err != nil {
			return nil, nil, err
		}
		changed = append(changed, path)
	}
	// A real forget also sweeps up 0-record volumes an older version left.
	// Each gets an empty sealed stand-in, which prepareForgetPlan turns into a
	// retire move on the same hash-checked path.
	if len(changed) > 0 && len(leftover) > 0 {
		empty, err := encodeRows(nil)
		for _, path := range leftover {
			if err == nil {
				err = seal(filepath.Join(stage, filepath.Base(path)), key, empty)
			}
			changed = append(changed, path)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return changed, found, nil
}

type forgetOptions struct {
	noReceipt bool
}

// forgetRecord forgets a message under every ID it is stored under and returns
// the number of messages removed (zero or one).
func forgetRecord(dir string, key [32]byte, id string, opt ...forgetOptions) (int, error) {
	ids := []string{id}
	if snap, err := defaultVaultCache.snapshot(dir, key); err == nil && digest.MatchString(id) {
		ids = snap.sameMessage(id)
	}
	gone := 0
	for _, one := range ids {
		n, err := forgetOne(dir, key, one, opt...)
		if err != nil {
			return gone, err
		}
		gone = max(gone, n)
	}
	return gone, nil
}

// forgetOne does it for one ID. Stage all replacements before changing any live name. Each rename replaces
// one whole file on the same filesystem, without retaining an old-volume copy.
func forgetOne(dir string, key [32]byte, id string, opt ...forgetOptions) (int, error) {
	if !digest.MatchString(id) {
		return 0, errFormat
	}
	forgetMu.Lock()
	defer forgetMu.Unlock()
	lock, err := lockForget(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer lock.Close()
	stage := filepath.Join(dir, ".xyz-forget")
	if err := recoverForget(dir, stage, key); err != nil {
		return 0, err
	}
	if err := core.MkdirPrivateExclusive(stage); err != nil {
		return 0, errPublish
	}
	prepared := false
	defer func() {
		if !prepared {
			os.RemoveAll(stage)
		}
	}()
	if !restricted(stage) {
		return 0, errPrivate
	}
	changed, gone, err := stageForget(dir, stage, key, id)
	if err != nil || len(changed) == 0 {
		return 0, err
	}
	if len(opt) == 0 || !opt[0].noReceipt {
		var names []string
		if tag := saidTag(gone); tag != "" {
			names = []string{tag}
		}
		if err := stageForgetReceipt(dir, stage, key, id, names...); err != nil {
			return 0, err
		}
		changed = append(changed, filepath.Join(dir, forgetReceiptFile))
	}
	// Before the entry goes: a sentence that retells it may not stay behind.
	if err := dropProposalsAbout(dir, key, id); err != nil {
		return 0, err
	}
	moves, err := prepareForgetPlan(stage, key, changed)
	if err != nil {
		return 0, err
	}
	prepared = true
	if err := publishForgetPlan(dir, stage, key, moves); err != nil {
		return 0, err
	}
	return 1, nil
}
