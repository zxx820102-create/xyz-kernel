package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// warn writes a notice to stderr, which never mixes into parseable stdout
// lines. It looks os.Stderr up on each call.
func warn(s string) {
	fmt.Fprint(os.Stderr, s)
}

// Candidate user-facing wording.
const receiptUnreadableNotice = "删除回执（forget-receipts.xyze）读不出来，没法核对有没有已忘记的内容，这次按原样读。 / The deletion receipt (forget-receipts.xyze) could not be read, so forgotten content was not checked and everything is read as it is.\n"

// Candidate user-facing wording.
const resavedNotice = "这句之前忘掉过，现在按你的意思重新记下。 / You had forgotten this one before; it is saved again now, as you asked.\n"

// dropForgotten applies the receipts of each folder named (the folder holding
// the capsule file, and for merge the folder the result lands in) to rows read
// from one capsule file, so show, list, find, drop and merge agree with the
// vault. An unreadable receipt skips the check and says so.
func dropForgotten(key [32]byte, rows []record, dirs ...string) []record {
	var sets []*forgottenSet
	seen := map[string]bool{}
	for _, d := range dirs {
		if d = filepath.Clean(d); seen[d] {
			continue
		}
		seen[d] = true
		set, err := loadForgotten(d, key)
		if err != nil {
			warn(receiptUnreadableNotice)
			continue
		}
		if set != nil {
			sets = append(sets, set)
		}
	}
	if len(sets) == 0 {
		return rows
	}
	return slices.DeleteFunc(rows, func(r record) bool {
		return slices.ContainsFunc(sets, func(s *forgottenSet) bool { return s.has(r["id"]) })
	})
}
