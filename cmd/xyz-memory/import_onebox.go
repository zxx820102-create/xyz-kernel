package main

import (
	"crypto/sha256"
	"encoding/hex"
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
func parseImportRows(byHand bool, source, filename string, raw []byte, seats ...seatIndex) ([]record, error) {
	if byHand {
		return parsePastedNote(raw)
	}
	return parseDirectInput(source, filename, raw, seats...)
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
