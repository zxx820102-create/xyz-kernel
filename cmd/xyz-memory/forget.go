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
// A volume this rewrites also loses every record the receipts hide in that
// very file (a restored old copy): a rewrite would otherwise seal them into a
// new file whose fingerprint is on no list, and they would read again. The
// optional receipt set says what is hidden; without it nothing else is dropped.
func stageForget(dir, stage string, key [32]byte, id string, known ...*forgottenSet) ([]string, error) {
	var hidden *forgottenSet
	if len(known) > 0 {
		hidden = known[0]
	}
	paths, err := listVaultVolumes(dir)
	if err != nil {
		return nil, errPrivate
	}
	var changed, leftover []string
	var found record
	for _, path := range paths {
		raw, err := openMemory(path, key)
		if err != nil {
			return nil, err
		}
		rows, err := decode(raw)
		if err != nil {
			return nil, err
		}
		idx := slices.IndexFunc(rows, func(r record) bool { return r["id"] == id })
		if len(rows) == 0 {
			leftover = append(leftover, path)
		}
		if idx < 0 {
			continue
		}
		if found != nil && !sameRecord(found, rows[idx]) {
			return nil, errDirConflict
		}
		found = rows[idx]
		rows = slices.Delete(rows, idx, idx+1)
		if hidden != nil {
			fileHash := sync.OnceValues(func() (string, error) { return forgetFileHash(path) })
			rows = slices.DeleteFunc(rows, func(r record) bool { return hidden.hides(r["id"], fileHash) })
		}
		raw, err = encodeRows(rows)
		if err != nil {
			return nil, err
		}
		// seal writes only ciphertext, using a fresh nonce, then reopens and
		// byte-checks the result before publishing it in the private staging area.
		if err := seal(filepath.Join(stage, filepath.Base(path)), key, raw); err != nil {
			return nil, err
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
			return nil, err
		}
	}
	return changed, nil
}

type forgetOptions struct {
	noReceipt bool
}

// forgetRecord returns the number of logical records removed (zero or one).
// Stage all replacements before changing any live name. Each rename replaces
// one whole file on the same filesystem, without retaining an old-volume copy.
func forgetRecord(dir string, key [32]byte, id string, opt ...forgetOptions) (int, error) {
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
	// An unreadable receipt hides nothing here; the receipt path below says so.
	known, damaged, kerr := loadForgottenForRead(dir, key)
	hidden := known
	if kerr != nil {
		hidden = nil
	}
	changed, err := stageForget(dir, stage, key, id, hidden)
	if err != nil || len(changed) == 0 {
		return 0, err
	}
	if len(opt) == 0 || !opt[0].noReceipt {
		changed, err = stageForgetBookkeeping(dir, stage, key, id, changed, receiptState{known, damaged, kerr})
		if err != nil {
			return 0, err
		}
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

// receiptState is what loadForgottenForRead said before the rewrite.
type receiptState struct {
	known   *forgottenSet
	damaged bool
	err     error
}

// stageForgetBookkeeping stages the receipt and records the volume list for a
// forget that keeps a receipt, and returns the files the plan must publish.
// Clearing a restored old copy of a forgotten record keeps the one existing
// receipt instead of logging a second time.
func stageForgetBookkeeping(dir, stage string, key [32]byte, id string, changed []string, st receiptState) ([]string, error) {
	known := st.known
	if st.err != nil {
		return nil, st.err
	}
	if st.damaged && known != nil {
		return nil, errForgetListDamaged
	}
	// A list that is gone, or unreadable with no receipt left to protect,
	// cannot say which old copies exist, so the new ID is not tagged and
	// stays hidden in every copy. An unreadable list is replaced.
	lost := forgetListLost(dir, known, st.damaged)
	if lost && st.damaged {
		if err := writeForgetVolumes(dir, key, forgetVolumes{}); err != nil {
			return nil, err
		}
	}
	// An ID an older build forgot stays hidden in every copy: the volumes
	// that build rewrote are not listed, so tagging the ID now would only
	// hide the copies listed from here on.
	tagID := known.covers(id)
	if !known.has(id) {
		if err := stageForgetReceipt(dir, stage, key, id); err != nil {
			return nil, err
		}
		changed = append(changed, filepath.Join(dir, forgetReceiptFile))
		tagID = !lost
	}
	if err := recordForgetVolumes(dir, key, id, changed, tagID); err != nil {
		return nil, err
	}
	return changed, nil
}
