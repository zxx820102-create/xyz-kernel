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
	"time"
)

const (
	forgetReceiptFile = "forget-receipts.xyze"
	legacyReceiptFile = "forget-receipts.jsonl"
	// Sealed list of the volume files forget rewrote (see forget_volumes.go).
	forgetVolumesFile = "forget-volumes.xyze"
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

// forgottenSet matches IDs against receipt rows. Like the receipt, it holds
// only keyed tags (and the two child keys in memory), never an ID or text.
type forgottenSet struct {
	idKey, legacyKey []byte
	tags             map[string]bool
	// covered: IDs whose forget listed the volumes it rewrote (staleVols).
	covered, staleVols, unlisted map[string]bool
}

func newForgottenSet(key [32]byte, rows []forgetReceipt, fv forgetVolumes) *forgottenSet {
	if len(rows) == 0 {
		return nil
	}
	s := &forgottenSet{idKey: receiptChild(key, "id"), legacyKey: receiptChild(key, "legacy"), tags: map[string]bool{},
		covered: map[string]bool{}, staleVols: map[string]bool{}, unlisted: map[string]bool{}}
	for _, t := range fv.Unlisted {
		s.unlisted[t] = true
	}
	for _, t := range fv.IDs {
		s.covered[t] = true
	}
	for _, v := range fv.Volumes {
		s.staleVols[v] = true
	}
	for _, r := range rows {
		if r.IDMAC != "" {
			s.tags["id:"+r.IDMAC] = true
		} else {
			s.tags["legacy:"+r.LegacyMAC] = true
		}
	}
	return s
}

// errForgetListDamaged: forget refuses while the volume list cannot be read.
// 候选措辞，待 Zack 定。
var errForgetListDamaged = errors.New("已忘记清单（forget-volumes.xyze）读不出来，forget 先不做；已忘记的内容一律不显示。如果有一句是你自己重新记回的，请再亲手 remember 一次就能找回。要继续删：加 --no-receipt 再运行一次（不用清单，但不留回执）。 / The forgotten-volumes list (forget-volumes.xyze) cannot be read, so forget is paused and forgotten content stays hidden. If you saved a sentence again yourself, run remember on it once more by hand to get it back. To go on deleting, run the same command with --no-receipt (no list needed, but no receipt is kept).")

// forgetListMissing: sealed receipts exist but the volume list is gone. A lost
// list looks just like receipts an older build left (it wrote no list), so
// forget goes on, but hides the ID it forgets in every copy. Plaintext legacy
// receipts predate the list, so they never count.
func forgetListMissing(dir string) bool {
	_, ce := os.Lstat(filepath.Join(dir, forgetReceiptFile))
	_, le := os.Lstat(filepath.Join(dir, legacyReceiptFile))
	_, ve := os.Lstat(filepath.Join(dir, forgetVolumesFile))
	return ce == nil && os.IsNotExist(le) && os.IsNotExist(ve)
}

// forgetListLost: the volume list is gone, or unreadable while no receipt is
// left that it protected. known and damaged come from loadForgottenForRead.
func forgetListLost(dir string, known *forgottenSet, damaged bool) bool {
	return forgetListMissing(dir) || (damaged && known == nil)
}

// loadForgotten returns nil, nil when the vault has no receipt.
func loadForgotten(dir string, key [32]byte) (*forgottenSet, error) {
	set, damaged, err := loadForgottenForRead(dir, key)
	if err == nil && damaged && set != nil {
		return nil, errForgetListDamaged
	}
	return set, err
}

// loadForgottenForRead is for reading. A receipt that reads but a volume list
// that does not leaves every forgotten ID uncovered, so each stays hidden in
// every copy; damaged tells the caller to say so. A receipt that does not read
// is an error: nothing can be hidden then.
func loadForgottenForRead(dir string, key [32]byte) (set *forgottenSet, damaged bool, err error) {
	rows, err := readForgetReceipts(dir, key)
	if err != nil {
		return nil, false, err
	}
	fv, ferr := readForgetVolumes(dir, key)
	if ferr != nil {
		fv = forgetVolumes{}
	}
	set = newForgottenSet(key, rows, fv)
	return set, ferr != nil, nil
}

// covers reports whether id's forget listed the volumes it rewrote. Such an
// ID may be saved again; IDs forgotten by older builds have no list, nor do
// those saved again by hand after such a forget (unlisted).
func (s *forgottenSet) covers(id string) bool {
	if s == nil {
		return false
	}
	tag := childTag(s.idKey, id)
	return s.covered[tag] && !s.unlisted[tag]
}

// hides reports whether a copy of a forgotten id in one volume file stays
// hidden. A covered ID is hidden only in byte copies of a rewritten volume;
// any other forgotten ID is hidden everywhere. fileHash runs only when
// needed; if it fails, the copy stays hidden.
func (s *forgottenSet) hides(id string, fileHash func() (string, error)) bool {
	if !s.has(id) {
		return false
	}
	if !s.covers(id) {
		return true
	}
	sum, err := fileHash()
	return err != nil || s.staleVols[sum]
}

func (s *forgottenSet) has(id string) bool {
	if s == nil {
		return false
	}
	if s.tags["id:"+childTag(s.idKey, id)] {
		return true
	}
	sum := sha256.Sum256([]byte(id))
	return s.tags["legacy:"+childTag(s.legacyKey, hex.EncodeToString(sum[:]))]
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

func stageForgetReceipt(dir, stage string, key [32]byte, id string) error {
	rows, err := readForgetReceipts(dir, key)
	if err != nil {
		return err
	}
	rows = append(rows, forgetReceipt{IDMAC: receiptTag(key, "id", id), Time: time.Now().UTC().Format(time.RFC3339Nano)})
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
