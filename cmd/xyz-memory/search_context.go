package main

import (
	"maps"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// A record from a ChatGPT or Claude export carries the time it was written (the
// optional "time" key). Every other record has none, and then the only time a
// vault holds is the moment its volume was sealed, written into the name:
// vol-20261220T182336Z-<hash>.xyze, i.e. when it entered the vault. alpha.2/3
// volumes (vol-0001.xyze) have no time at all; they are reported as such, never
// given a guessed one.
var volTimeRe = regexp.MustCompile("^vol-(\\d{8}T\\d{6}Z)-")

func volumeTime(base string) (time.Time, bool) {
	m := volTimeRe.FindStringSubmatch(base)
	if m == nil {
		return time.Time{}, false
	}
	t, err := time.Parse("20060102T150405Z", m[1])
	return t, err == nil
}

// timeOf is the time the record was written when it says so, else the sealing
// time of the volume that holds id, if its name has one.
func (s *vaultSnapshot) timeOf(id string) (time.Time, bool) {
	if t, err := time.Parse(timeLayout, s.byID[id]["time"]); err == nil {
		return t, true
	}
	return volumeTime(s.volOf[id])
}

// withSavedTime is record id as compact rewrites it. The only trace of when a
// note was saved is the name of its volume, and compacting replaces that volume,
// so the time moves into the record. An export message without a time is left
// alone: importing the same export again can still supply the real one.
func (s *vaultSnapshot) withSavedTime(id string) record {
	r := s.byID[id]
	t, ok := volumeTime(s.volOf[id])
	if r["role"] != "note" || r["time"] != "" || !ok {
		return r
	}
	return withMeta(maps.Clone(r), t, "", "")
}

// searchSpan is one run of a snippet; H marks text that matched the query.
type searchSpan struct {
	T string `json:"t"`
	H bool   `json:"h,omitempty"`
}

const (
	defaultContext = 200 // characters kept on each side of a hit
	maxContext     = 5 << 10
)

func lowerRunes(s string) []rune {
	r := []rune(s)
	for i, c := range r {
		r[i] = unicode.ToLower(c) // one rune in, one rune out: indices stay aligned
	}
	return r
}

func indexAll(hay, needle []rune) [][2]int {
	var out [][2]int
	if len(needle) == 0 {
		return out
	}
	for i := 0; i+len(needle) <= len(hay); i++ {
		j := 0
		for j < len(needle) && hay[i+j] == needle[j] {
			j++
		}
		if j == len(needle) {
			out = append(out, [2]int{i, i + len(needle)})
			i += len(needle) - 1
		}
	}
	return out
}

// hitRanges finds where the query matched inside text: the whole query first,
// otherwise each query word and its bilingual concept partners.
func hitRanges(text []rune, query string) [][2]int {
	q := lowerRunes(strings.TrimSpace(query))
	if len(q) == 0 {
		return nil
	}
	if r := indexAll(text, q); len(r) > 0 {
		return r
	}
	toks := expandConceptTokens(tokenizeLocal(string(q)))
	words := make([]string, 0, len(toks))
	for t := range toks {
		words = append(words, t)
	}
	sort.Slice(words, func(i, j int) bool { return words[i] < words[j] })
	var all [][2]int
	for _, w := range words {
		all = append(all, indexAll(text, lowerRunes(w))...)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i][0] != all[j][0] {
			return all[i][0] < all[j][0]
		}
		return all[i][1] > all[j][1]
	})
	var merged [][2]int
	for _, r := range all {
		if n := len(merged); n > 0 && r[0] < merged[n-1][1] {
			if r[1] > merged[n-1][1] {
				merged[n-1][1] = r[1]
			}
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// buildSnippet cuts ctx characters before and after the densest cluster of hits
// (ctx<=0: the whole text). Counts are in characters, not bytes. truncated says
// the snippet is shorter than the text.
func buildSnippet(text, query string, ctx int) (spans []searchSpan, truncated bool) {
	orig := []rune(text)
	n := len(orig)
	hits := hitRanges(lowerRunes(text), query)
	lo, hi := 0, n
	if ctx > 0 {
		if ctx > maxContext {
			ctx = maxContext
		}
		if len(hits) == 0 {
			hi = min(n, 2*ctx)
		} else {
			// hits are sorted and do not overlap, so starts and ends both increase:
			// the hits inside a window are those ending by whi minus those starting before wlo.
			best, bestN := 0, -1
			for i, h := range hits {
				wlo, whi := max(0, h[0]-ctx), min(n, h[1]+ctx)
				endsBy := sort.Search(len(hits), func(j int) bool { return hits[j][1] > whi })
				startsBefore := sort.Search(len(hits), func(j int) bool { return hits[j][0] >= wlo })
				if c := endsBy - startsBefore; c > bestN {
					best, bestN = i, c
				}
			}
			lo, hi = max(0, hits[best][0]-ctx), min(n, hits[best][1]+ctx)
		}
	}
	truncated = lo > 0 || hi < n
	pos := lo
	emit := func(to int, hit bool) {
		if to > pos {
			spans = append(spans, searchSpan{T: string(orig[pos:to]), H: hit})
			pos = to
		}
	}
	if lo > 0 {
		spans = append(spans, searchSpan{T: "…"})
	}
	for _, h := range hits {
		if h[1] <= lo || h[0] >= hi {
			continue
		}
		emit(max(h[0], lo), false)
		emit(min(h[1], hi), true)
	}
	emit(hi, false)
	if hi < n {
		spans = append(spans, searchSpan{T: "…"})
	}
	return spans, truncated
}
