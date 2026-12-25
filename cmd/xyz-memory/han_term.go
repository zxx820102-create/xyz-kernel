package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Entries are indexed by pairs of Han characters, so a query term of a single
// character (猫) would never meet an entry that says 猫换粮了. Such a term is
// looked for in the text itself.
func loneHan(term string) (rune, bool) {
	r, n := utf8.DecodeRuneInString(term)
	return r, n == len(term) && unicode.Is(unicode.Han, r)
}

func inEntry(toks map[string]bool, text, term string) bool {
	if toks[term] {
		return true
	}
	_, lone := loneHan(term)
	return lone && strings.Contains(text, term)
}

// entriesWith is the number of entries a term appears in, for its rarity weight.
func (s *vaultSnapshot) entriesWith(term string) int {
	if r, lone := loneHan(term); lone {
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
