package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// markUnlisted records IDs whose earlier copies no list names (see forgetVolumes).
func markUnlisted(dir string, key [32]byte, known *forgottenSet, ids []string) error {
	fv, err := readForgetVolumes(dir, key)
	if err != nil {
		return err
	}
	n := len(fv.Unlisted)
	for _, id := range ids {
		if !known.covers(id) {
			fv.Unlisted = append(fv.Unlisted, receiptTag(key, "id", id))
		}
	}
	if len(fv.Unlisted) == n {
		return nil
	}
	return writeForgetVolumes(dir, key, fv)
}

// retractForget removes ids from the deletion receipt after the owner saved a
// forgotten sentence again by hand. Format kept; with no row left the file is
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
	rows, err := readForgetReceipts(dir, key)
	if err != nil || len(rows) == 0 {
		return err
	}
	// Marker first: a crash between the two steps leaves a harmless extra mark.
	if known, err := loadForgotten(dir, key); err == nil {
		if err := markUnlisted(dir, key, known, ids); err != nil {
			return err
		}
	}
	cur, old := filepath.Join(dir, forgetReceiptFile), filepath.Join(dir, legacyReceiptFile)
	_, curErr := os.Lstat(cur)
	legacy := os.IsNotExist(curErr)
	idTags, legacyTags := map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		sum := sha256.Sum256([]byte(id))
		idTags[receiptTag(key, "id", id)] = true
		legacyTags[receiptTag(key, "legacy", hex.EncodeToString(sum[:]))] = true
	}
	var buf bytes.Buffer
	kept := 0
	if legacy {
		data, err := os.ReadFile(old)
		if err != nil {
			return errPrivate
		}
		for _, line := range bytes.SplitAfter(data, []byte("\n")) {
			row, err := decodeReceipt(bytes.TrimSuffix(line, []byte("\n")), key, true)
			if len(line) > 0 && (err != nil || !legacyTags[row.LegacyMAC]) {
				buf.Write(line)
				kept++
			}
		}
	} else {
		enc := json.NewEncoder(&buf)
		for _, row := range rows {
			if idTags[row.IDMAC] || legacyTags[row.LegacyMAC] {
				continue
			}
			if enc.Encode(row) != nil || buf.Len() > maxJSON {
				return errPublish
			}
			kept++
		}
	}
	if kept == len(rows) {
		return nil
	}
	target := cur
	if legacy {
		target = old
	}
	if kept == 0 {
		if err := os.Remove(target); err != nil {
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
	if legacy {
		err = os.WriteFile(staged, buf.Bytes(), 0o600)
	} else {
		err = seal(staged, key, buf.Bytes())
	}
	if err != nil {
		return errPublish
	}
	if os.Rename(staged, target) != nil {
		return errPublish
	}
	return syncVaultDir(dir)
}
