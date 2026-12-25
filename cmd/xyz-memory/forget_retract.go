package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// retractForget takes ids back out of the deletion receipt after the owner saved
// a forgotten sentence again by hand. Format kept; with no row left the file is
// removed, since an empty receipt file reads as damaged.
func retractForget(dir string, key [32]byte, ids []string) error {
	forgetMu.Lock()
	defer forgetMu.Unlock()
	lock, err := lockForget(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer lock.Close()
	if err := recoverForget(dir, filepath.Join(dir, ".xyz-forget"), key); err != nil {
		return err
	}
	return dropReceiptRows(dir, key, ids)
}

// nameReceipts adds to a receipt found by an old ID the message's own name
// (saidTag), the way a new receipt has it: from then on the message is known
// under any ID, also where nothing tells its old number. named: old ID -> name.
func nameReceipts(dir string, key [32]byte, named map[string]string) error {
	forgetMu.Lock()
	defer forgetMu.Unlock()
	lock, err := lockForget(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := recoverForget(dir, filepath.Join(dir, ".xyz-forget"), key); err != nil {
		return err
	}
	target := filepath.Join(dir, forgetReceiptFile)
	if _, err := os.Lstat(target); err != nil {
		return err // only the plain log of a much older version: the next forget moves it
	}
	rows, err := readForgetReceipts(dir, key)
	if err != nil {
		return err
	}
	names := map[string]string{}
	for id, name := range named {
		sum := sha256.Sum256([]byte(id))
		names[receiptTag(key, "id", id)] = name
		names[receiptTag(key, "legacy", hex.EncodeToString(sum[:]))] = name
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, row := range rows {
		add := []forgetReceipt{row}
		if name := names[row.IDMAC+row.LegacyMAC]; name != "" {
			add = append(add, forgetReceipt{IDMAC: receiptTag(key, "id", name), Time: row.Time})
		}
		for _, r := range add {
			if enc.Encode(r) != nil || b.Len() > maxJSON {
				return errPublish
			}
		}
	}
	return replaceReceipt(dir, key, target, b.Bytes(), false)
}

func dropReceiptRows(dir string, key [32]byte, ids []string) error {
	rows, err := readForgetReceipts(dir, key)
	if err != nil || len(rows) == 0 {
		return err
	}
	idTags, legacyTags := retractTags(key, ids)
	target, keep := filepath.Join(dir, forgetReceiptFile), keptRows
	_, curErr := os.Lstat(target)
	legacy := os.IsNotExist(curErr)
	if legacy {
		target, keep = filepath.Join(dir, legacyReceiptFile), keptLegacyLines
	}
	buf, kept, err := keep(target, key, rows, idTags, legacyTags)
	if err != nil || kept == len(rows) {
		return err
	}
	if kept == 0 {
		if os.Remove(target) != nil {
			return errPublish
		}
		return syncVaultDir(dir)
	}
	return replaceReceipt(dir, key, target, buf, legacy)
}

func retractTags(key [32]byte, ids []string) (idTags, legacyTags map[string]bool) {
	idTags, legacyTags = map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		sum := sha256.Sum256([]byte(id))
		idTags[receiptTag(key, "id", id)] = true
		legacyTags[receiptTag(key, "legacy", hex.EncodeToString(sum[:]))] = true
	}
	return idTags, legacyTags
}

// keptRows re-encodes the current receipt without the retracted rows. The row of
// a saidTag follows its ID's, with the same time, and goes with it.
func keptRows(_ string, _ [32]byte, rows []forgetReceipt, idTags, legacyTags map[string]bool) (buf []byte, kept int, err error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	last := ""
	for _, row := range rows {
		if idTags[row.IDMAC] || legacyTags[row.LegacyMAC] || row.Time == last {
			last = row.Time
			continue
		}
		if enc.Encode(row) != nil || b.Len() > maxJSON {
			return nil, 0, errPublish
		}
		kept++
	}
	return b.Bytes(), kept, nil
}

// keptLegacyLines keeps the plaintext log's own lines, which cannot be rebuilt from rows.
func keptLegacyLines(path string, key [32]byte, _ []forgetReceipt, _, legacyTags map[string]bool) (buf []byte, kept int, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, errPrivate
	}
	var b bytes.Buffer
	for _, line := range bytes.SplitAfter(data, []byte("\n")) {
		row, err := decodeReceipt(bytes.TrimSuffix(line, []byte("\n")), key, true)
		if len(line) > 0 && (err != nil || !legacyTags[row.LegacyMAC]) {
			b.Write(line)
			kept++
		}
	}
	return b.Bytes(), kept, nil
}

// replaceReceipt publishes the new receipt with one rename.
func replaceReceipt(dir string, key [32]byte, target string, buf []byte, legacy bool) error {
	if legacy {
		if core.AtomicWriteFile(target, buf, 0o600) != nil {
			return errPublish
		}
		return syncVaultDir(dir)
	}
	tmp, err := os.MkdirTemp(dir, ".xyz-memory-*")
	if err != nil {
		return errPublish
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, filepath.Base(target))
	if seal(staged, key, buf) != nil || os.Rename(staged, target) != nil {
		return errPublish
	}
	return syncVaultDir(dir)
}
