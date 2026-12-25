package main

import (
	_ "embed"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// The words a person looks with are often not the words that were said: 饮品 now,
// 咖啡 then. near_words.txt lists everyday ways of saying the same thing, and
// under them the kinds of it. What is found this way is shown apart, after
// everything that holds the words themselves, and is never passed off as a match.
//
//go:embed near_words.txt
var nearWordsText string

const (
	nearMost = 5  // entries offered for other words
	nearWhen = 10 // with this many matches there is enough to look at
)

// nearGroup: every word of same stands for the others; a kind stands for same,
// but not for the other kinds (咖啡 does not bring up 可乐).
type nearGroup struct{ same, kinds []string }

var nearGroups = sync.OnceValue(func() (groups []nearGroup) {
	for line := range strings.Lines(strings.ToLower(nearWordsText)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		same, kinds, _ := strings.Cut(line, ">")
		if g := (nearGroup{strings.Fields(same), strings.Fields(kinds)}); len(g.same) > 0 {
			groups = append(groups, g)
		}
	}
	return groups
})

// others gives the words to look for besides those in q; none if q has no word of the group.
func (g nearGroup) others(q string, words []string) []string {
	in := func(w string) bool { return mentions(q, words, w) }
	var out []string
	switch {
	case slices.ContainsFunc(g.same, in):
		out = slices.Concat(g.same, g.kinds)
	case slices.ContainsFunc(g.kinds, in):
		out = slices.Clone(g.same)
	}
	return slices.DeleteFunc(out, in)
}

// mentions: a word of one Han character, or one in Latin letters, has to stand
// alone; inside other words it means something else (车 in 车间, car in care).
func mentions(q string, words []string, w string) bool {
	r, n := utf8.DecodeRuneInString(w)
	if n == len(w) || !unicode.Is(unicode.Han, r) {
		return slices.Contains(words, w)
	}
	return strings.Contains(q, w)
}

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// near finds entries that say what q asks for in other words, best first,
// leaving out those in shown. The second result is the words each one was found
// by, to mark them. A group that fits many entries tells little and counts little.
func (s *vaultSnapshot) near(q string, shown []string, fits func(id string) bool) (ids []string, by map[string][]string) {
	q = strings.ToLower(topicOf(q))
	words := splitWords(q)
	score := map[string]float64{}
	by = map[string][]string{}
	for _, g := range nearGroups() {
		look := g.others(q, words)
		if len(look) == 0 {
			continue
		}
		found := map[string][]string{}
		for _, id := range s.order {
			text := strings.ToLower(s.byID[id]["text"])
			var entryWords []string // split once, and only if some word needs it
			for _, w := range look {
				if !strings.Contains(text, w) {
					continue
				}
				if entryWords == nil {
					entryWords = splitWords(text)
				}
				if r, n := utf8.DecodeRuneInString(w); n == len(w) || !unicode.Is(unicode.Han, r) {
					if unicode.Is(unicode.Han, r) || !slices.Contains(entryWords, w) {
						continue // a lone character inside a sentence is part of some other word as often as not
					}
				}
				found[id] = append(found[id], w)
			}
		}
		weight := math.Log(1 + float64(len(s.order))/float64(1+len(found)))
		for id, ws := range found {
			if !slices.Contains(shown, id) && fits(id) {
				score[id] += weight
				by[id] = append(by[id], ws...)
			}
		}
	}
	for id := range score {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if s.hitBefore(score[a], a, score[b], b) {
			return -1
		}
		return 1
	})
	return ids[:min(len(ids), nearMost)], by
}

// nearItems keeps to the source and dates the person picked, and like every
// list shows what counts now before what it replaced.
func (o searchOpts) nearItems(snap *vaultSnapshot, shown []string) (items []vaultSearchItem) {
	sf := strings.TrimSpace(o.Source)
	ids, by := snap.near(o.Query, shown, func(id string) bool {
		in, dated := o.inWindow(snap, id)
		return (sf == "" || snap.byID[id]["source"] == sf) && (!o.windowed() || (in && dated))
	})
	for _, id := range snap.withCurrent(ids, nearMost+2) {
		if !slices.Contains(shown, id) {
			items = append(items, o.item(snap, id, strings.Join(by[id], " ")))
		}
	}
	return items
}
