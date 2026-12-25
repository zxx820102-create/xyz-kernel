package main

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	errBadDate   = errors.New("日期要写成 YYYY-MM-DD，月份写成 YYYY-MM（或只写两位月份，指今年）；--to 不能早于 --from，也不能和 --month 一起用。 / Dates look like YYYY-MM-DD, months like YYYY-MM (or just a two-digit month for this year); --to may not be before --from, and --month cannot be combined with them.")
	errAmbiguous = errors.New("这个记录 ID 开头对上了不止一条，请多写几位。 / That ID prefix matches more than one record; give more characters.")
)

const (
	defaultAroundK = 5
	maxAroundK     = 25
	minIDPrefix    = 8
	laterHead      = 160 // characters of the entry that counts now, shown under a replaced one
)

// searchOpts drives searchVaultContext. Context is characters on each side of a
// hit (0 = whole text). From/To are a half-open window [From,To) on the time the
// record's volume was sealed; a zero bound is open. Around, when set, lists the
// K records on either side by vault order and ignores the other filters.
type searchOpts struct {
	Query, Source string
	Limit         int
	ForPage       bool // the page: entries that came in together stay in their order, and other words for the same thing are tried
	Context       int
	From, To      time.Time
	Around        string
	K             int
	asked         askedState // which entries were confirmed, and when
}

func (o searchOpts) windowed() bool { return !o.From.IsZero() || !o.To.IsZero() }

// parseDateWindow turns --from/--to/--month into [lo,hi). Days are read in loc,
// the viewer's own clock, because the volume time is stored in UTC. --to names a
// whole day and includes it.
func parseDateWindow(from, to, month string, loc *time.Location, now time.Time) (lo, hi time.Time, err error) {
	if month != "" {
		if from != "" || to != "" {
			return lo, hi, errBadDate
		}
		m := month
		if len(m) == 2 {
			m = now.In(loc).Format("2006") + "-" + m
		}
		first, e := time.ParseInLocation("2006-01", m, loc)
		if e != nil {
			return lo, hi, errBadDate
		}
		return first, first.AddDate(0, 1, 0), nil
	}
	if from != "" {
		if lo, err = time.ParseInLocation("2006-01-02", from, loc); err != nil {
			return time.Time{}, time.Time{}, errBadDate
		}
	}
	if to != "" {
		day, e := time.ParseInLocation("2006-01-02", to, loc)
		if e != nil {
			return time.Time{}, time.Time{}, errBadDate
		}
		hi = day.AddDate(0, 0, 1)
	}
	if !lo.IsZero() && !hi.IsZero() && !hi.After(lo) {
		return time.Time{}, time.Time{}, errBadDate
	}
	return lo, hi, nil
}

func (o searchOpts) item(snap *vaultSnapshot, id string, query string) vaultSearchItem {
	r := snap.byID[id]
	it := vaultSearchItem{ID: id, Source: r["source"], Role: r["role"], Text: r["text"], Volume: snap.volOf[id], Title: r["title"], Conv: r["conv"]}
	it.Snippet, it.Cut = buildSnippet(r["text"], query, o.Context)
	if t, ok := snap.timeOf(id); ok {
		it.Time = t.UTC().Format(time.RFC3339)
	}
	if now := snap.current(id); now != id {
		it.Later, it.LaterText = now, textHead(sentenceOf(snap.byID[now]), laterHead)
	}
	_, it.Replaces = parseUpdate(r)
	it.Confirmed = o.asked.confirmed(id)
	return it
}

func resolveAround(snap *vaultSnapshot, ref string) (string, error) {
	return snap.resolveID(snap.order, ref)
}

// searchVaultContext is the search behind the search command and Studio. With no
// date window and no Around it returns what searchVaultDir returns, in the same
// order, plus a snippet and a time per record. MCP keeps calling searchVaultDir.
func searchVaultContext(dir string, key [32]byte, o searchOpts) (vaultSearchResult, error) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return vaultSearchResult{}, err
	}
	res := vaultSearchResult{Volumes: snap.volCount, Total: len(snap.byID), Repeated: len(snap.twinOf), BySource: map[string]int{}, Matches: []vaultSearchItem{}}
	for k, v := range snap.bySource {
		res.BySource[k] = v
	}
	res.noteHidden(snap)
	o.asked = loadAsked(dir, key)
	if o.Around != "" {
		return o.aroundResult(snap, res)
	}
	return o.rankedResult(snap, res), nil
}

// aroundResult lists the K records on either side of o.Around in vault order.
func (o searchOpts) aroundResult(snap *vaultSnapshot, res vaultSearchResult) (vaultSearchResult, error) {
	id, err := resolveAround(snap, o.Around)
	if err != nil {
		return res, err
	}
	k := o.K
	if k <= 0 {
		k = defaultAroundK
	}
	k = min(k, maxAroundK)
	for i := max(0, snap.seq[id]-k); i <= min(len(snap.order)-1, snap.seq[id]+k); i++ {
		it := o.item(snap, snap.order[i], "")
		it.Self = snap.order[i] == id
		res.Matches = append(res.Matches, it)
	}
	res.Matched = len(res.Matches)
	return res, nil
}

const maxTitled = 3 // conversations shown because their title holds the query, never more than a third of the list

// withTitled puts the first entry of every conversation whose title holds the
// whole query in front: people remember a chat by its name, and the page shows
// that name, so looking for it must find the chat.
func (s *vaultSnapshot) withTitled(query string, ids []string, limit int) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if utf8.RuneCountInString(q) < mcpQueryMinRunes {
		return ids
	}
	var titled []string
	seen := map[string]bool{}
	for _, id := range s.order {
		title := s.byID[id]["title"]
		if title == "" || seen[title] || len(titled) >= min(maxTitled, limit/3) || !strings.Contains(strings.ToLower(title), q) {
			continue
		}
		seen[title] = true
		titled = append(titled, id)
	}
	out := titled
	for _, id := range ids {
		if !slices.Contains(titled, id) {
			out = append(out, id)
		}
	}
	return out
}

type scoredHit struct {
	id    string
	score float64
}

// inWindow reports whether the record's volume time falls in the date window; ok=false means it has no time.
func (o searchOpts) inWindow(snap *vaultSnapshot, id string) (in, ok bool) {
	t, ok := snap.timeOf(id)
	if !ok {
		return false, false
	}
	return !((!o.From.IsZero() && t.Before(o.From)) || (!o.To.IsZero() && !t.Before(o.To))), true
}

// rankedResult scores every record against the query (and source/date filters), orders the hits
// and keeps the first Limit.
func (o searchOpts) rankedResult(snap *vaultSnapshot, res vaultSearchResult) vaultSearchResult {
	limit := o.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := strings.ToLower(strings.TrimSpace(o.Query))
	sf := strings.TrimSpace(o.Source)
	qToks, expQ := queryTokens(q)
	var hits []scoredHit
	for _, id := range snap.order {
		r := snap.byID[id]
		if sf != "" && r["source"] != sf {
			continue
		}
		sc := scoreBM25Record(q, qToks, expQ, id, r["text"], snap)
		if sc <= 0 {
			continue
		}
		if o.windowed() {
			in, dated := o.inWindow(snap, id)
			if !dated {
				res.Undated++
				continue
			}
			if !in {
				continue
			}
		}
		hits = append(hits, scoredHit{id, sc})
	}
	byTime := q == "" && o.windowed()
	sort.SliceStable(hits, func(i, j int) bool {
		if byTime {
			return snap.seq[hits[i].id] < snap.seq[hits[j].id] // no words: time order
		}
		a, b := hits[i].id, hits[j].id
		if o.ForPage && q == "" {
			ta, oka := snap.timeOf(a)
			if tb, okb := snap.timeOf(b); oka == okb && ta.Equal(tb) {
				return snap.seq[a] < snap.seq[b]
			}
		}
		return snap.hitBefore(hits[i].score, a, hits[j].score, b)
	})
	res.Matched = len(hits)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.id
	}
	if q != "" && sf == "" && !o.windowed() { // a source or date the person picked stays exactly that
		ids = snap.withCurrent(snap.withTitled(q, ids, limit), limit)
	}
	res.Matched = max(res.Matched, len(ids))
	for _, id := range ids {
		res.Matches = append(res.Matches, o.item(snap, id, o.Query))
	}
	if o.ForPage && q != "" && len(ids) < nearWhen {
		res.Near = o.nearItems(snap, ids)
	}
	return res
}
