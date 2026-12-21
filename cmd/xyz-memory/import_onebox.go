package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// One-box import: the person never says where a file comes from; the content does.

// parsePastedNote stores typed or pasted text as one note, whatever it looks like:
// text from the note box is never sniffed as an export. The id matches what an
// older Studio gave the same note (source text, file:note.md), so a repeat is skipped.
func parsePastedNote(raw []byte) ([]record, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" || len(text) > maxText {
		return nil, errFormat
	}
	sum := sha256.Sum256(raw)
	return []record{makeRecord("text", hex.EncodeToString(sum[:]), "file:note.md", "note", text)}, nil
}

// parseImportRows is the Studio's one door in: typed text is a note, anything else is
// recognised from its content (source is only a hint older callers may still send).
func parseImportRows(byHand bool, source, filename string, raw []byte) ([]record, error) {
	if byHand {
		return parsePastedNote(raw)
	}
	return parseDirectInput(source, filename, raw)
}

// recognisedKind says what a parse found: the one source of every row, or "mixed".
func recognisedKind(rows []record) string {
	kind := ""
	for _, r := range rows {
		if kind != "" && r["source"] != kind {
			return "mixed"
		}
		kind = r["source"]
	}
	return kind
}

// crossSource finds the stored copy of a sentence that an older Studio saved
// under another source label (the person picked one from a list, or an old
// command line said --source). The id covers the source, so the same sentence
// from the same file now gets a new id; this is how it is still seen as the
// same one. Same file hash, role and text, and a different source: a stored
// copy is used up by one incoming row, so two equal sentences at two positions
// stay two.
type crossSource struct {
	snap  *vaultSnapshot
	shas  map[string]bool
	byKey map[string][]string
}

func newCrossSource(snap *vaultSnapshot, incoming []record) *crossSource {
	shas := map[string]bool{}
	for _, r := range incoming {
		shas[r["source_sha256"]] = true
	}
	return &crossSource{snap: snap, shas: shas}
}

func contentKey(r record) string {
	b, _ := json.Marshal([]string{r["source_sha256"], r["role"], r["text"]})
	return string(b)
}

// rebase gives r the id and source of the stored copy it repeats, so the usual
// same-id merge adds only a missing time or title. With no such copy, or when
// the two disagree on a time, r comes back unchanged and is a new record.
func (c *crossSource) rebase(r record, existing map[string]record) record {
	if _, ok := existing[r["id"]]; ok {
		return r
	}
	if c.byKey == nil {
		c.byKey = map[string][]string{}
		for _, id := range c.snap.order {
			if s, ok := c.snap.byID[id]; ok && c.shas[s["source_sha256"]] {
				c.byKey[contentKey(s)] = append(c.byKey[contentKey(s)], id)
			}
		}
	}
	k := contentKey(r)
	for i, id := range c.byKey[k] {
		prev := c.snap.byID[id]
		if prev["source"] == r["source"] {
			continue
		}
		moved := maps.Clone(r)
		moved["id"], moved["source"] = id, prev["source"]
		if _, ok := mergeRecords(prev, moved); !ok {
			continue
		}
		c.byKey[k] = slices.Delete(slices.Clone(c.byKey[k]), i, i+1)
		return moved
	}
	return r
}
