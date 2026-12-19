package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const forgetReceiptFile = "forget-receipts.jsonl"

type forgetReceipt struct {
	IDHash string `json:"id_sha256"`
	Time   string `json:"time"`
}

var (
	forgetMu        sync.Mutex
	errForgetBusy   = errors.New("vault rewrite already in progress")
	errForgetCommit = errors.New("vault rewrite interrupted. Retry the confirmed operation with the same vault and key. If it still fails, check permissions and .xyz-forget before changing any files")
)

// Scan physical volumes. The search snapshot intentionally coalesces identical
// records, so its single volume name cannot identify every copy of a record.
func stageForget(dir, stage string, key [32]byte, id string) ([]string, error) {
	paths, err := listVaultVolumes(dir)
	if err != nil {
		return nil, errPrivate
	}
	var changed []string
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
		if idx < 0 {
			continue
		}
		if found != nil && !sameRecord(found, rows[idx]) {
			return nil, errDirConflict
		}
		found = rows[idx]
		raw, err = encodeRows(slices.Delete(rows, idx, idx+1))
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
	return changed, nil
}

// Only carry forward complete lines in the exact two-field format we write.
// An unrelated file at the receipt path must not be replaced or copied.
func validForgetReceipts(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	for len(data) > 0 {
		line, rest, ok := bytes.Cut(data, []byte("\n"))
		var row forgetReceipt
		if !ok || json.Unmarshal(line, &row) != nil || !digest.MatchString(row.IDHash) {
			return false
		}
		canonical, err := json.Marshal(row)
		if err != nil || !bytes.Equal(canonical, line) {
			return false
		}
		if _, err := time.Parse(time.RFC3339Nano, row.Time); err != nil {
			return false
		}
		data = rest
	}
	return true
}

func stageForgetReceipt(dir, stage, id string) error {
	path := filepath.Join(dir, forgetReceiptFile)
	var old []byte
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		if err != nil || !privateFile(path, maxJSON) {
			return errPrivate
		}
		old, err = os.ReadFile(path)
		if err != nil || !validForgetReceipts(old) {
			return errPrivate
		}
	}
	sum := sha256.Sum256([]byte(id))
	row, err := json.Marshal(forgetReceipt{hex.EncodeToString(sum[:]), time.Now().UTC().Format(time.RFC3339Nano)})
	if err != nil || len(old)+len(row)+1 > maxJSON {
		return errPublish
	}
	data := append(append(old, row...), '\n')
	tmp := filepath.Join(stage, forgetReceiptFile)
	if core.AtomicWriteFile(tmp, data, 0o600) != nil || !privateFile(tmp, maxJSON) {
		return errPublish
	}
	return nil
}

// forgetRecord returns the number of logical records removed (zero or one).
// Stage all replacements before changing any live name. Each rename replaces
// one whole file on the same filesystem, without retaining an old-volume copy.
func forgetRecord(dir string, key [32]byte, id string) (int, error) {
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
	if err := os.Mkdir(stage, 0o700); err != nil {
		return 0, errPublish
	}
	prepared := false
	defer func() {
		if !prepared {
			os.RemoveAll(stage)
		}
	}()
	changed, err := stageForget(dir, stage, key, id)
	if err != nil || len(changed) == 0 {
		return 0, err
	}
	if err := stageForgetReceipt(dir, stage, id); err != nil {
		return 0, err
	}
	moves, err := prepareForgetPlan(stage, key, append(changed, filepath.Join(dir, forgetReceiptFile)))
	if err != nil {
		return 0, err
	}
	prepared = true
	if err := publishForgetPlan(dir, stage, key, moves); err != nil {
		return 0, err
	}
	return 1, nil
}
