package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	forgetReceiptFile = "forget-receipts.xyze"
	legacyReceiptFile = "forget-receipts.jsonl"
)

type forgetReceipt struct {
	IDMAC     string `json:"id_hmac_sha256,omitempty"`
	LegacyMAC string `json:"legacy_hmac_sha256,omitempty"`
	Time      string `json:"time"`
}

// Use independent domains for current IDs and legacy digests. Neither
// child key is used for volume encryption or stored on disk.
func receiptChild(key [32]byte, purpose string) []byte {
	derive := hmac.New(sha256.New, key[:])
	derive.Write([]byte("xyz-memory/forget/" + purpose + "/v1"))
	return derive.Sum(nil)
}

func childTag(child []byte, input string) string {
	mac := hmac.New(sha256.New, child)
	mac.Write([]byte(input))
	return hex.EncodeToString(mac.Sum(nil))
}

func receiptTag(key [32]byte, purpose, input string) string {
	return childTag(receiptChild(key, purpose), input)
}

// forgottenSet answers one question: was this ID forgotten? It holds only keyed
// tags (and the two child keys in memory), never an ID or any text. The answer
// depends on the ID alone, not on which volume file the record turns up in.
type forgottenSet struct {
	idKey, legacyKey []byte
	ids, digests     map[string]string // check value -> time of the receipt; of IDs, and of the digests an old plaintext log kept
	// tagged: some receipt has a saidTag. plainUntil is the time of the last one
	// that has none and may need one, a day later for clocks that disagree.
	tagged     bool
	plainUntil string
	named      map[string]bool // check values of the IDs that have a saidTag beside them
	elsewhere  []*forgottenSet // what came with backups of other computers, see receipt_moved.go
}

// saidTag names a message by what does not depend on any file: conversation,
// time, role and text. "" for a record with neither conversation nor time: role
// and text alone would also name every other "ok". A deletion receipt keeps a
// keyed check value of it, in a row of its own right after the ID's row and with
// the same time, so older versions read the file as before.
func saidTag(r record) string {
	if r["conv"] == "" && r["time"] == "" {
		return ""
	}
	raw, _ := json.Marshal([]string{schema, "said", r["conv"], r["time"], r["role"], r["text"]})
	sum := sha256.Sum256(raw)
	return "said:" + hex.EncodeToString(sum[:])
}

// loadForgotten returns nil, nil when the vault has no receipt.
func loadForgotten(dir string, key [32]byte) (*forgottenSet, error) {
	rows, err := readForgetReceipts(dir, key)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return newForgottenSet(key, rows), nil
}

func newForgottenSet(key [32]byte, rows []forgetReceipt) *forgottenSet {
	own, moved := splitMoved(rows)
	s := newReceiptSet(receiptChild(key, "id"), receiptChild(key, "legacy"), own)
	for _, m := range moved {
		if other := m.set(); other != nil {
			s.elsewhere = append(s.elsewhere, other)
		}
	}
	return s
}

func newReceiptSet(idKey, legacyKey []byte, rows []forgetReceipt) *forgottenSet {
	s := &forgottenSet{idKey: idKey, legacyKey: legacyKey, ids: map[string]string{}, digests: map[string]string{}, named: map[string]bool{}}
	for i, r := range rows {
		if r.IDMAC != "" {
			s.ids[r.IDMAC] = r.Time
		} else {
			s.digests[r.LegacyMAC] = r.Time
		}
		paired := (i > 0 && rows[i-1].Time == r.Time) || (i+1 < len(rows) && rows[i+1].Time == r.Time)
		s.tagged = s.tagged || paired
		if i+1 < len(rows) && rows[i+1].Time == r.Time {
			s.named[r.IDMAC+r.LegacyMAC] = true
		}
		if at, err := time.Parse(time.RFC3339Nano, r.Time); err == nil && !paired && !strings.HasSuffix(r.Time, untraceable) {
			s.plainUntil = max(s.plainUntil, at.UTC().AddDate(0, 0, 1).Format(timeLayout))
		}
	}
	return s
}

func decodeReceipt(line []byte, key [32]byte, legacy bool) (forgetReceipt, error) {
	var row forgetReceipt
	if legacy {
		var old struct {
			IDHash string `json:"id_sha256"`
			Time   string `json:"time"`
		}
		if !canonicalReceipt(line, &old) || !digest.MatchString(old.IDHash) {
			return row, errPrivate
		}
		// The original ID is unavailable. Wrap its digest under a different
		// child key so a holder of the ID can still check it after migration.
		row.LegacyMAC = receiptTag(key, "legacy", old.IDHash)
		row.Time = old.Time
	} else if !canonicalReceipt(line, &row) {
		return row, errPrivate
	}
	if (row.IDMAC == "") == (row.LegacyMAC == "") || !digest.MatchString(row.IDMAC+row.LegacyMAC) {
		return row, errPrivate
	}
	if _, err := time.Parse(time.RFC3339Nano, row.Time); err != nil {
		return row, errPrivate
	}
	return row, nil
}

func canonicalReceipt(line []byte, target any) bool {
	if json.Unmarshal(line, target) != nil {
		return false
	}
	raw, err := json.Marshal(target)
	return err == nil && bytes.Equal(raw, line)
}

func readForgetReceipts(dir string, key [32]byte) ([]forgetReceipt, error) {
	current, old := filepath.Join(dir, forgetReceiptFile), filepath.Join(dir, legacyReceiptFile)
	_, ce := os.Lstat(current)
	_, le := os.Lstat(old)
	legacy := os.IsNotExist(ce)
	var data []byte
	var err error
	switch {
	case legacy && os.IsNotExist(le):
		return nil, nil
	case ce == nil && os.IsNotExist(le):
		data, err = openMemory(current, key)
	case legacy && le == nil && privateFile(old, maxJSON):
		data, err = os.ReadFile(old)
	default:
		return nil, errPrivate
	}
	if err != nil || len(data) == 0 || len(data) > maxJSON {
		return nil, errPrivate
	}
	var rows []forgetReceipt
	for len(data) > 0 {
		line, rest, ok := bytes.Cut(data, []byte("\n"))
		if !ok {
			return nil, errPrivate
		}
		row, err := decodeReceipt(line, key, legacy)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
		data = rest
	}
	return rows, nil
}

// errReceiptUnreadable pauses a forget that keeps a receipt. --no-receipt does not read it.
// 候选措辞，待项目负责人定。
var errReceiptUnreadable = errors.New("删除回执（forget-receipts.xyze）读不出来，所以带回执的 forget 先不做，什么都没改。要继续删：在同一条命令后面加 --no-receipt（不留回执，也不碰原来的回执）。 / The deletion receipt (forget-receipts.xyze) cannot be read, so forget with a receipt is paused and nothing changed. To go on deleting, run the same command with --no-receipt (no receipt is kept, and the old one is not touched).")

// untraceable ends the time of a receipt whose ID never had a chat number in it:
// a note. It is UTC written the long way, which every version reads.
const untraceable = "+00:00"

// receiptRows is what a forgotten ID leaves: its own row, and for a message with
// a saidTag one for that.
func receiptRows(key [32]byte, id string, gone []record) []forgetReceipt {
	row := forgetReceipt{IDMAC: receiptTag(key, "id", id), Time: time.Now().UTC().Format(time.RFC3339Nano)}
	rows := []forgetReceipt{row}
	for _, r := range gone {
		if tag := saidTag(r); tag != "" {
			rows = append(rows, forgetReceipt{IDMAC: receiptTag(key, "id", tag), Time: row.Time})
		} else if r["role"] == "note" {
			rows[0].Time = strings.TrimSuffix(row.Time, "Z") + untraceable
		}
	}
	return rows
}

// stageForgetReceipt adds the receipt of a forgotten ID; gone is its record.
func stageForgetReceipt(dir, stage string, key [32]byte, id string, gone ...record) error {
	rows, err := readForgetReceipts(dir, key)
	if err != nil {
		return errReceiptUnreadable
	}
	// Clearing a hidden copy of an ID already forgotten keeps its one row.
	if !newForgottenSet(key, rows).hider().has(id) {
		rows = append(rows, receiptRows(key, id, gone)...)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, row := range rows {
		if enc.Encode(row) != nil || buf.Len() > maxJSON {
			return errPublish
		}
	}
	return seal(filepath.Join(stage, forgetReceiptFile), key, buf.Bytes())
}

func verifyForgetReceipt(dir string, key [32]byte, id string) (bool, error) {
	rows, err := readForgetReceipts(dir, key)
	if err != nil {
		return false, err
	}
	// A plaintext legacy log cannot authenticate the supplied key by itself.
	if _, err := os.Lstat(filepath.Join(dir, legacyReceiptFile)); err == nil {
		vols, err := listVaultVolumes(dir)
		if err != nil || len(vols) == 0 {
			return false, errPrivate
		}
		if _, err := openMemory(vols[0], key); err != nil {
			return false, err
		}
	}
	tag := receiptTag(key, "id", id)
	sum := sha256.Sum256([]byte(id))
	legacy := receiptTag(key, "legacy", hex.EncodeToString(sum[:]))
	for _, r := range rows {
		if hmac.Equal([]byte(r.IDMAC), []byte(tag)) || hmac.Equal([]byte(r.LegacyMAC), []byte(legacy)) {
			return true, nil
		}
	}
	return false, nil
}
