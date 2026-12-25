package main

import (
	"encoding/hex"
	"slices"
	"strings"
	"time"
)

// A backup brings its deletion receipt along. Its rows are check values made
// with the key of the computer it comes from, and nothing can turn them into
// ones of the key here, so they stay as they are, between two rows that carry
// the two keys they are checked with (never the vault key itself). They only
// keep things from coming in; what this vault holds already is not hidden by
// what was forgotten elsewhere. Versions that do not know the marked rows read
// them as receipts that match nothing.
const movedMark = "+00:01" // ends the time of a marked row

type movedReceipts struct {
	idKey, legacyKey string // hex
	rows             []forgetReceipt
}

func (r forgetReceipt) marked() bool { return strings.HasSuffix(r.Time, movedMark) }

// splitMoved tells the rows of this vault from those that came with backups.
func splitMoved(rows []forgetReceipt) (own []forgetReceipt, moved []movedReceipts) {
	inside := false
	for i, r := range rows {
		switch {
		case !r.marked() && inside:
			moved[len(moved)-1].rows = append(moved[len(moved)-1].rows, r)
		case !r.marked():
			own = append(own, r)
		case inside && r.LegacyMAC != "": // the second of the two opening rows
		case inside:
			inside = false
		case r.IDMAC != "" && i+1 < len(rows) && rows[i+1].marked() && rows[i+1].LegacyMAC != "":
			moved, inside = append(moved, movedReceipts{idKey: r.IDMAC, legacyKey: rows[i+1].LegacyMAC}), true
		}
	}
	return own, moved
}

func (m movedReceipts) encode(at string) []forgetReceipt {
	out := []forgetReceipt{{IDMAC: m.idKey, Time: at}, {LegacyMAC: m.legacyKey, Time: at}}
	return append(append(out, m.rows...), forgetReceipt{IDMAC: m.idKey, Time: at})
}

// takeReceipts notes in dir what was forgotten in the vault at from, and in
// those it had taken over itself. It reports whether that vault had forgotten
// anything. A later backup of the same computer replaces the earlier rows.
func takeReceipts(dir string, key [32]byte, from string, old [32]byte) (bool, error) {
	theirs, err := readForgetReceipts(from, old)
	if err != nil || len(theirs) == 0 {
		return false, err
	}
	own, bring := splitMoved(theirs)
	here := hex.EncodeToString(receiptChild(key, "id"))
	bring = slices.DeleteFunc(bring, func(m movedReceipts) bool { return m.idKey == here }) // this vault's own, back again
	if len(own) > 0 {
		bring = append(bring, movedReceipts{hex.EncodeToString(receiptChild(old, "id")), hex.EncodeToString(receiptChild(old, "legacy")), own})
	}
	return len(bring) > 0, editReceipts(dir, key, func(rows []forgetReceipt) []forgetReceipt {
		out, before := splitMoved(rows)
		at := strings.TrimSuffix(time.Now().UTC().Format(time.RFC3339Nano), "Z") + movedMark
		for _, m := range append(slices.DeleteFunc(before, func(m movedReceipts) bool {
			return slices.ContainsFunc(bring, func(b movedReceipts) bool { return b.idKey == m.idKey })
		}), bring...) {
			out = append(out, m.encode(at)...)
		}
		return out
	})
}

func (m movedReceipts) set() *forgottenSet {
	id, err1 := hex.DecodeString(m.idKey)
	legacy, err2 := hex.DecodeString(m.legacyKey)
	if err1 != nil || err2 != nil {
		return nil
	}
	return newReceiptSet(id, legacy, m.rows)
}
