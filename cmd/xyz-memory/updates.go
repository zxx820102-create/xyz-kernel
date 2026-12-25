package main

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// An update is an ordinary note whose last line says when it was decided and
// which entries it replaces:
//
//	国庆原来打算去云南，现在改去青岛，房子订好了。
//	（YYYY-MM-DD 改定，取代 id:25c0c4e3719e）
//
// Nothing else in the vault knows about updates, so older versions read one as
// plain text, and it survives compact, export and a move to another computer.
// Candidate wording (候选措辞): changing it leaves updates already stored unread.
var updateLine = regexp.MustCompile(`^(?:（(\d{4}-\d{2}-\d{2}) 改定，取代((?: id:[0-9a-f]{12})+)）|\(changed (\d{4}-\d{2}-\d{2}), replaces((?: id:[0-9a-f]{12})+)\))$`)

const shortIDLen = 12

// datedNote is what gets stored for a sentence the person kept on day: with the
// entries it replaces, if any.
func datedNote(sentence, day string, replaces []string) string {
	zh := strings.IndexFunc(sentence, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
	if len(replaces) == 0 {
		if zh {
			return sentence + "\n（" + day + " 记下）"
		}
		return sentence + "\n(noted " + day + ")"
	}
	var refs strings.Builder
	for _, id := range replaces {
		refs.WriteString(" id:" + id[:shortIDLen])
	}
	if zh {
		return sentence + "\n（" + day + " 改定，取代" + refs.String() + "）"
	}
	return sentence + "\n(changed " + day + ", replaces" + refs.String() + ")"
}

// sentenceOf is an update without that last line: what the person decided.
func sentenceOf(r record) string {
	if _, replaces := parseUpdate(r); len(replaces) > 0 {
		text := strings.TrimRight(r["text"], "\r\n ")
		if i := strings.LastIndexByte(text, '\n'); i > 0 {
			return text[:i]
		}
	}
	return r["text"]
}

// keptRecord is the one way a sentence the person kept enters the vault.
func keptRecord(note string) record {
	sum := sha256.Sum256([]byte(note))
	return makeRecord("text", hex.EncodeToString(sum[:]), "kept", "note", note)
}

// parseUpdate reads that last line back: the day and the short IDs it replaces.
// The record ID covers where a text came from, so a dropped file or a pasted note
// that ends in such a line is not an update. (An xyz.memory.v1 file brings its
// own IDs; the person importing one is moving a vault, and it is taken as such.)
func parseUpdate(r record) (day string, replaces []string) {
	if r["role"] != "note" {
		return "", nil
	}
	text := strings.TrimRight(r["text"], "\r\n ")
	m := updateLine.FindStringSubmatch(text[strings.LastIndexByte(text, '\n')+1:])
	if m == nil || r["id"] != keptRecord(r["text"])["id"] {
		return "", nil
	}
	refs := strings.Fields(m[2] + m[4])
	for i := range refs {
		refs[i] = strings.TrimPrefix(refs[i], "id:")
	}
	return m[1] + m[3], refs
}

// indexUpdates records, for every entry an update names, the update made last.
func (s *vaultSnapshot) indexUpdates() {
	s.updatedBy, s.named = map[string]string{}, map[string]bool{}
	days := map[string]string{}
	shown := map[string]string{} // short ID of a twin -> short ID of the entry shown for it
	for twin, first := range s.twinOf {
		shown[twin[:shortIDLen]] = first[:shortIDLen]
	}
	for _, id := range s.order {
		day, replaces := parseUpdate(s.byID[id])
		if day == "" {
			continue
		}
		days[id] = day
		for _, old := range replaces {
			s.named[old] = true
			if first, ok := shown[old]; ok {
				old = first
			}
			prev, ok := s.updatedBy[old]
			if !ok || day > days[prev] || (day == days[prev] && s.hitBefore(0, id, 0, prev)) {
				s.updatedBy[old] = id
			}
		}
	}
}

// current follows the updates from id to the entry that counts now, which is id
// itself for an entry nobody has replaced.
func (s *vaultSnapshot) current(id string) string {
	for range len(s.updatedBy) {
		next, ok := s.updatedBy[id[:shortIDLen]]
		if !ok || next == id {
			break
		}
		id = next
	}
	return id
}

// withCurrent puts what counts now in front of every replaced entry in a ranked
// list, keeping at most limit: the outdated sentence is often the only one a
// search finds, because people change their minds in other words.
func (s *vaultSnapshot) withCurrent(ids []string, limit int) []string {
	out := make([]string, 0, min(len(ids), limit))
	for _, id := range ids {
		for _, next := range []string{s.current(id), id} {
			if len(out) < limit && !slices.Contains(out, next) {
				out = append(out, next)
			}
		}
	}
	return out
}

// retelling lists the updates that say in their own words what a message said:
// they stay when it is forgotten, and the person should know. ids are all the
// IDs it had (sameMessage, asked before it was forgotten).
func (s *vaultSnapshot) retelling(ids ...string) []string {
	var out []string
	for _, other := range s.order {
		if _, replaces := parseUpdate(s.byID[other]); slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(replaces, id[:shortIDLen]) }) {
			out = append(out, other)
		}
	}
	return out
}
