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
	nearMost = 5    // entries offered for other words
	nearWhen = 10   // with this many matches there is enough to look at
	nearAsk  = 8    // characters from which on it is a question, not a word to look for
	nearAll  = 0.99 // from here on the best match holds every word asked for
	nearHalf = 0.5  // a best match that holds less than this of a question was met by chance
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
	return ids, by
}

// addNear offers entries that say it in other words: after the matches when
// there are few, and in turn with them when a whole question met its matches
// only by a word or two. In turn, not before them: in a real vault the first
// match is the right one more often than not.
func (o searchOpts) addNear(snap *vaultSnapshot, res *vaultSearchResult, ids []string, q string, qToks map[string]bool) {
	held := 0.0
	for i, id := range ids[:min(len(ids), 2)] {
		if i == 0 || snap.current(id) == ids[0] { // the first may stand there for the one it replaced
			held = max(held, snap.covered(id, q, qToks))
		}
	}
	res.Sure = held > nearAll
	chance := len(ids) > 0 && utf8.RuneCountInString(q) >= nearAsk && held < nearHalf
	if !chance && len(ids) >= nearWhen {
		return
	}
	if !chance {
		res.Near = o.nearItems(snap, ids)
		return
	}
	near := o.nearItems(snap, nil)
	if len(near) == 0 {
		return
	}
	item, order := map[string]vaultSearchItem{}, [2][]string{}
	for i, list := range [][]vaultSearchItem{near, res.Matches} { // a match keeps its own marks
		for _, m := range list {
			item[m.ID] = m
			order[i] = append(order[i], m.ID)
		}
	}
	both := []vaultSearchItem{}
	for _, id := range takeTurns(order[1], order[0], len(item)) {
		both = append(both, item[id])
	}
	res.Matches, res.Mixed = both, true
}

// covered is how much of the question the entry holds, its rare words counting most.
func (s *vaultSnapshot) covered(id, q string, qToks map[string]bool) float64 {
	text := s.byID[id]["text"]
	if strings.Contains(strings.ToLower(text), q) || strings.Contains(strings.ToLower(s.byID[id]["title"]), q) {
		return 1
	}
	all, held := 0.0, 0.0
	for t := range qToks {
		w := math.Log(1 + float64(len(s.order))/float64(1+s.entriesWith(t)))
		if all += w; inEntry(s.docToks[id], text, t) {
			held += w
		}
	}
	if all == 0 {
		return 1
	}
	return held / all
}

// nearItems keeps to the source and dates the person picked, and like every
// list shows what counts now before what it replaced.
func (o searchOpts) nearItems(snap *vaultSnapshot, shown []string) (items []vaultSearchItem) {
	sf := strings.TrimSpace(o.Source)
	fits := func(id string) bool {
		in, dated := o.inWindow(snap, id)
		return (sf == "" || snap.byID[id]["source"] == sf) && (!o.windowed() || (in && dated))
	}
	listed, by := snap.near(o.Query, shown, fits)
	alike := snap.alike(o.Query, func(id string) bool { return slices.Contains(shown, id) || !fits(id) })
	for _, id := range snap.withCurrent(takeTurns(listed, alike, nearMost), nearMost+2) {
		if slices.Contains(shown, id) {
			continue
		}
		words := by[id]
		if s := senses(); len(words) == 0 && s != nil {
			words = s.reasons(o.Query, snap.byID[id]["text"])
		}
		items = append(items, o.item(snap, id, strings.Join(words, " ")))
	}
	return items
}

// takeTurns gives the first n of two lists, one from each in turn. The list
// people wrote and the one computed from texts find different things, and
// neither knows better which is right.
func takeTurns(a, b []string, n int) (out []string) {
	for i := 0; len(out) < n && (i < len(a) || i < len(b)); i++ {
		for _, list := range [][]string{a, b} {
			if i < len(list) && len(out) < n && !slices.Contains(out, list[i]) {
				out = append(out, list[i])
			}
		}
	}
	return out
}
