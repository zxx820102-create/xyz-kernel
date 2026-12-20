package main

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"unicode/utf8"
)

// runScanGarbled lists records that look like binary read as text (the
// pre-fix Studio stored dragged-in audio this way). It prints IDs, sources and
// counts only, never the text, and it never writes to the vault.
func runScanGarbled(dir string, key [32]byte, out io.Writer) error {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(snap.byID))
	for id := range snap.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	garbled := 0
	for _, id := range ids {
		r := snap.byID[id]
		text := []byte(r["text"])
		if !looksNonText(text) {
			continue
		}
		garbled++
		bad := bytes.Count(text, []byte(string(utf8.RuneError)))
		if _, err := fmt.Fprintf(out, "id=%s source=%q source_sha256=%s fffd=%d runes=%d volume=%s\n", id, r["source"], r["source_sha256"], bad, utf8.RuneCount(text), snap.volOf[id]); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "garbled=%d records=%d（只列不删；请先打开看一眼确认是乱码（show --in DIR/卷 --id ID），确认了再决定要不要 forget ID / read-only, nothing removed; open each one first (show --in DIR/VOLUME --id ID) to confirm it is garbled before any forget）\n", garbled, len(ids))
	return err
}
