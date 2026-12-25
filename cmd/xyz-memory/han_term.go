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

// askingWords only ask; they say nothing about what is looked for. In a small
// vault every sentence that happens to hold one of them would come first.
var askingWords = strings.NewReplacer(func() (pairs []string) {
	for _, w := range []string{
		"我上次说的", "我上次说", "我之前说的", "我之前说", "我以前说的", "我以前说", "我说过", "上次说", "之前说", "来着",
		"什么时候", "什么样", "什么", "多少", "怎么样", "怎么办", "怎么", "哪里", "哪儿", "哪个", "哪些", "哪天", "是不是", "有没有", "为什么",
	} {
		pairs = append(pairs, w, " ")
	}
	return pairs
}()...)

// topicOf is the query without the words that only ask, or all of it when
// nothing else is left.
func topicOf(q string) string {
	if t := askingWords.Replace(q); len(tokenizeLocal(t)) > 0 {
		return t
	}
	return q
}

func queryTokens(q string) (qToks, expQ map[string]bool) {
	q = topicOf(q)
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
