package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Entries are indexed by pairs of Han characters, so a query word of a single
// character (猫) would never meet an entry that says 猫换粮了. Such a word is
// looked for in the text itself. It must stand alone in the query: the 月 and 日
// of 4月8日 are pieces of a date and keep matching as before.

// loneMark starts a query term that is one Han character on its own. The
// tokenizer yields only letters and digits, so no token can look like one.
const loneMark = "*"

func queryTokens(q string) (qToks, expQ map[string]bool) {
	qToks = tokenizeLocal(q)
	expQ = expandConceptTokens(qToks)
	words := strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		if r, n := utf8.DecodeRuneInString(w); n == len(w) && unicode.Is(unicode.Han, r) {
			for _, toks := range []map[string]bool{qToks, expQ} {
				delete(toks, w)
				toks[loneMark+w] = true
			}
		}
	}
	return qToks, expQ
}

func inEntry(toks map[string]bool, text, term string) bool {
	if w, lone := strings.CutPrefix(term, loneMark); lone {
		return strings.Contains(text, w)
	}
	return toks[term]
}

// entriesWith is the number of entries a term appears in, for its rarity weight.
func (s *vaultSnapshot) entriesWith(term string) int {
	if w, lone := strings.CutPrefix(term, loneMark); lone {
		r, _ := utf8.DecodeRuneInString(w)
		return s.hanFreq[r]
	}
	return s.docFreq[term]
}

// countHan adds one entry's distinct Han characters to freq; seen is scratch space.
func countHan(freq map[rune]int, seen map[rune]bool, text string) {
	clear(seen)
	for _, r := range text {
		if unicode.Is(unicode.Han, r) && !seen[r] {
			seen[r] = true
			freq[r]++
		}
	}
}
