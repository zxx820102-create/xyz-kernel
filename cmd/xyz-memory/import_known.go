package main

import (
	"cmp"
	"maps"
	"slices"
)

// longText: a sentence this long (20 Chinese characters) hardly turns up twice
// by chance. Shorter ones ("好的", "go on") prove nothing on their own.
const longText = 60

// recogniser settles which incoming rows the vault already has, or was told to
// forget, under another ID: another version gave the ID, or the person once
// picked another source label. One stored copy answers for one incoming row, so
// two equal sentences in two places stay two.
type recogniser struct {
	snap     *vaultSnapshot
	seats    seatIndex
	shared   map[seat]bool        // node IDs that more than one conversation uses
	copies   map[copyKey][]string // stored IDs by what identifies them
	done     map[string]bool      // incoming IDs that are settled
	taken    map[string]bool      // stored IDs that have their incoming row
	as       map[string]string    // incoming ID -> stored ID of the same sentence
	gone     map[string]bool      // incoming ID -> forgotten under another ID
	have     map[string]bool      // incoming ID -> part of a file already stored as one entry
	numbered map[string]bool      // stored files whose IDs hold numbers that were worked out
	placed   map[seat]int         // old number of a conversation, by its seat in this import
	forgot   func(id string) bool
	find     placeFinder
	unsure   int // rows not checked against every old receipt, see searchReceipts
}

// copyKey: role and text, plus one of convMark, timeMark, fileMark, or "" for a
// stored record that has neither a conversation nor a time.
type copyKey struct{ role, text, mark string }

func keyOf(r record, mark string) copyKey { return copyKey{r["role"], r["text"], mark} }

func convMark(r record) string                { return "conv " + r["conv"] }
func timeMark(r record) string                { return "time " + r["time"] + " " + r["source"] }
func fileMark(r record, source string) string { return "file " + source + " " + r["source_sha256"] }

// agree: nothing says that a and b are two different messages.
func agree(a, b record) bool {
	for _, k := range []string{"conv", "time"} {
		if a[k] != "" && b[k] != "" && a[k] != b[k] {
			return false
		}
	}
	return true
}

func recognise(snap *vaultSnapshot, incoming []record, seats []seatIndex) *recogniser {
	k := &recogniser{snap: snap, forgot: snap.forgotten.asker(), shared: map[seat]bool{}, copies: map[copyKey][]string{},
		done: map[string]bool{}, taken: map[string]bool{}, as: map[string]string{}, gone: map[string]bool{}, have: map[string]bool{}, numbered: map[string]bool{}, placed: map[seat]int{},
		find: placeFinder{left: searchBudget, size: map[string]int{}, shift: map[string][]int{}}}
	for _, m := range seats {
		k.seats = m
	}
	for _, r := range incoming {
		id := r["id"]
		if whole := k.seats[id].whole; whole != "" && k.settleWhole(id, whole) {
			continue
		}
		if snap.holds(id) {
			k.taken[id], k.done[id] = true, true
		} else if k.forgot(id) {
			k.done[id] = true
		}
	}
	if (len(snap.order) == 0 && snap.forgotten == nil) || !slices.ContainsFunc(incoming, k.open) {
		return k
	}
	k.indexCopies()
	k.pairByMarks(incoming)
	for _, r := range incoming {
		if tag := saidTag(r); tag != "" && k.open(r) && k.forgot(tag) {
			k.forget(r["id"])
		}
	}
	chats := k.chats(incoming)
	k.pairByNumber(chats)
	for _, c := range chats {
		k.pairStrangers(c)
	}
	k.searchReceipts(chats)
	return k
}

// settleWhole: a long file that an older version stored as one entry is not
// stored a second time in parts, and one that was forgotten does not come back
// in parts. The person can forget the old entry and drop the file in by hand.
func (k *recogniser) settleWhole(id, whole string) bool {
	switch {
	case k.forgot(whole):
		k.forget(id)
	case k.snap.holds(whole):
		k.done[id], k.have[id] = true, true
	default:
		return false
	}
	return true
}

func (k *recogniser) open(r record) bool { return !k.done[r["id"]] }

// stored gives r the ID and source of the stored copy it repeats, so the usual
// same-ID merge adds only a missing time, title or conversation.
func (k *recogniser) stored(r record) record {
	id, ok := k.as[r["id"]]
	if !ok {
		return r
	}
	r = maps.Clone(r)
	r["id"], r["source"] = id, k.snap.byID[id]["source"]
	return r
}

func (k *recogniser) indexCopies() {
	for _, id := range k.snap.order {
		r := k.snap.byID[id]
		marks := []string{fileMark(r, r["source"])}
		if r["conv"] != "" {
			marks = append(marks, convMark(r))
		}
		if r["time"] != "" {
			marks = append(marks, timeMark(r))
		}
		if r["conv"] == "" && r["time"] == "" {
			marks = append(marks, "")
		}
		for _, m := range marks {
			k.copies[keyOf(r, m)] = append(k.copies[keyOf(r, m)], id)
		}
	}
}

func (k *recogniser) pair(r record, id string) {
	k.as[r["id"]], k.done[r["id"]], k.taken[id] = id, true, true
	if plain := keyOf(r, ""); len(k.copies[plain]) > 0 {
		k.copies[plain] = slices.DeleteFunc(k.copies[plain], func(v string) bool { return v == id })
	}
}

func (k *recogniser) forget(id string) { k.gone[id], k.done[id] = true, true }

func (k *recogniser) take(r record, mark string, ok func(prev record) bool) {
	if !k.open(r) {
		return
	}
	for _, id := range k.copies[keyOf(r, mark)] {
		if prev := k.snap.byID[id]; !k.taken[id] && agree(prev, r) && ok(prev) {
			k.pair(r, id)
			return
		}
	}
}

// pairByMarks goes from the surest sign to the weakest, all rows at each step:
// same conversation and time; same conversation, one side without a time; same
// time and source, one side without a conversation; same file under another
// source label.
func (k *recogniser) pairByMarks(incoming []record) {
	always := func(record) bool { return true }
	for _, r := range incoming {
		if r["conv"] != "" && r["time"] != "" {
			k.take(r, convMark(r), func(prev record) bool { return prev["time"] != "" })
		}
	}
	for _, r := range incoming {
		if r["conv"] != "" {
			k.take(r, convMark(r), always)
		}
	}
	for _, r := range incoming {
		if r["time"] != "" {
			k.take(r, timeMark(r), always)
		}
	}
	labels := slices.Sorted(maps.Keys(k.snap.bySource))
	for _, r := range incoming {
		for _, source := range labels {
			if source != r["source"] {
				k.take(r, fileMark(r, source), always)
			}
		}
	}
}

// chat is one conversation of the import. seat holds its file and number.
type chat struct {
	seat seat
	rows []record
}

func (k *recogniser) chats(incoming []record) []chat {
	var out []chat
	at, node, seen := map[seat]int{}, map[seat]int{}, map[string]bool{}
	for _, r := range incoming {
		s, ok := k.seats[r["id"]]
		if !ok || s.whole != "" || seen[r["id"]] { // two exports in one import hold the same rows
			continue
		}
		seen[r["id"]] = true
		k.find.size[s.file] = max(k.find.size[s.file], s.conv+1)
		own := seat{file: s.file, node: s.node}
		if n, met := node[own]; met && n != s.conv {
			k.shared[own] = true
		}
		node[own] = s.conv
		c := seat{file: s.file, conv: s.conv}
		if _, met := at[c]; !met {
			at[c] = len(out)
			out = append(out, chat{seat: c})
		}
		out[at[c]].rows = append(out[at[c]].rows, r)
	}
	return out
}

// ownNode: the node ID belongs to this one message, so an old ID that fits it
// fits nothing else. A Claude message only has its number in the conversation.
func (k *recogniser) ownNode(s seat) bool {
	return s.kind == "cg" && len(s.node) >= 16 && !k.shared[seat{file: s.file, node: s.node}]
}

// mayBeForgotten: some receipt was written without a saidTag, and not before
// this message existed.
func (k *recogniser) mayBeForgotten(r record) bool {
	return k.open(r) && k.snap.forgotten != nil && k.snap.forgotten.plainUntil != "" && r["time"] <= k.snap.forgotten.plainUntil
}

// clue is what one stored file says about a chat: rows of the chat it holds.
type clue struct {
	chat
	file, source string
	rows         []record // the best few, best first
	all          int      // how many there were
}

// worth ranks a row as a clue: the longer the surer, but very long ones are slow to hash.
func worth(r record) int {
	if n := len(r["text"]); n <= 2<<10 {
		return n
	}
	return longText
}

func (k *recogniser) clues(c chat) []clue {
	var out []clue
	for _, r := range c.rows {
		var ids []string
		if r["conv"] != "" {
			ids = k.copies[keyOf(r, convMark(r))]
		}
		if plain := k.copies[keyOf(r, "")]; k.open(r) && len(plain) > 0 {
			ids = append(slices.Clone(ids), plain[:min(len(plain), 8)]...)
		}
		for _, id := range ids {
			prev := k.snap.byID[id]
			if k.done[id] { // stored under the ID it has now, which holds no number
				continue
			}
			i := slices.IndexFunc(out, func(v clue) bool { return v.file == prev["source_sha256"] })
			if i < 0 {
				i = len(out)
				out = append(out, clue{chat: c, file: prev["source_sha256"], source: prev["source"]})
			}
			if n := len(out[i].rows); n == 0 || out[i].rows[n-1]["id"] != r["id"] {
				out[i].rows = append(out[i].rows, r)
			}
		}
	}
	for i := range out {
		slices.SortStableFunc(out[i].rows, func(a, b record) int { return cmp.Compare(worth(b), worth(a)) })
		out[i].all = len(out[i].rows)
		out[i].rows = out[i].rows[:min(out[i].all, 3)]
	}
	return out
}

// pairByNumber works out which number each chat had when an older version stored
// it, from messages that are still there, and then knows the old ID of every
// other message of that chat: stored, or forgotten.
func (k *recogniser) pairByNumber(chats []chat) {
	ask := map[int]bool{}
	for i, c := range chats {
		if slices.ContainsFunc(c.rows, func(r record) bool { return k.open(r) && len(k.copies[keyOf(r, "")]) > 0 }) {
			ask[i] = true
		}
		if slices.ContainsFunc(c.rows, k.mayBeForgotten) { // its neighbours tell how far numbers moved
			ask[i-1], ask[i], ask[i+1] = true, true, true
		}
	}
	var all []clue
	for i, c := range chats {
		if ask[i] {
			all = append(all, k.clues(c)...)
		}
	}
	// The surest first: they show how far the numbers moved, and take their own
	// copies before a new chat that happens to open with the same words.
	slices.SortStableFunc(all, func(a, b clue) int {
		return cmp.Or(cmp.Compare(worth(b.rows[0]), worth(a.rows[0])), cmp.Compare(b.all, a.all))
	})
	for _, c := range all {
		n, ok := k.number(c)
		if !ok {
			continue
		}
		k.find.found(c.seat, n)
		k.numbered[c.file], k.placed[c.seat] = true, n
		for _, r := range c.chat.rows {
			if !k.open(r) {
				continue
			}
			id := k.seats[r["id"]].oldID(c.source, r).at(n)
			if k.free(id, r) && !k.taken[id] {
				k.pair(r, id)
			} else if k.forgot(id) {
				k.forget(r["id"])
			}
		}
	}
}

// number finds the n under which the clue's rows are stored. One hit on an own
// node ID or on the same conversation is proof. Otherwise the chat must fit:
// every row up to the last one found, or, if no number does that, most of them
// with a long one among them.
func (k *recogniser) number(c clue) (int, bool) {
	olds := make([]*oldID, len(c.rows))
	for i, r := range c.rows {
		olds[i] = k.seats[r["id"]].oldID(c.source, r)
	}
	nearly, ok := 0, false
	for n := range k.find.numbers(c.seat) {
		for i, r := range c.rows {
			if !k.find.spend(olds[i]) {
				return nearly, ok
			}
			id := olds[i].at(n)
			prev, stored := k.snap.byID[id]
			if !stored || prev["source_sha256"] != c.file || !k.free(id, r) {
				continue
			}
			if prev["conv"] != "" || k.ownNode(k.seats[r["id"]]) {
				return n, true
			}
			switch f := k.fits(c.chat, c.source, n); {
			case f.found == f.reach && (f.sure() || len(c.chat.rows) == 1 && k.find.usual(c.seat, n)):
				return n, true
			case !ok && f.long && 2*f.found >= f.reach:
				nearly, ok = n, true
			}
		}
	}
	return nearly, ok
}

// free: the stored record can be r's copy. One with a conversation may already
// have its row: it still shows the number of the chat.
func (k *recogniser) free(id string, r record) bool {
	prev, ok := k.snap.byID[id]
	return ok && agree(prev, r) && (!k.taken[id] || prev["conv"] != "")
}

// fit says how well a chat fits an old number: how many of its rows are stored
// or forgotten there, out of how many up to the last such row (chats only grow
// at the end), and whether a long one is among them.
type fit struct {
	found, reach int
	long         bool
}

// sure: one "好的" may well stand at the same place in another chat.
func (f fit) sure() bool { return f.found > 1 || f.long }

func (k *recogniser) fits(c chat, source string, n int) (f fit) {
	for i, r := range c.rows {
		old := k.seats[r["id"]].oldID(source, r)
		k.find.spend(old)
		if id := old.at(n); k.free(id, r) || k.forgot(id) {
			f = fit{f.found + 1, i + 1, f.long || len(r["text"]) >= longText}
		}
	}
	return f
}

// pairStrangers is for stored records without conversation or time that another
// program wrote (scripts/memory), whose IDs say nothing here: role, text and
// source must match, and at least one long sentence of the chat must be there.
func (k *recogniser) pairStrangers(c chat) {
	copyOf := func(r record) string {
		if !k.open(r) {
			return ""
		}
		for _, id := range k.copies[keyOf(r, "")] {
			if prev := k.snap.byID[id]; prev["source"] == r["source"] && !k.numbered[prev["source_sha256"]] {
				return id
			}
		}
		return ""
	}
	if !slices.ContainsFunc(c.rows, func(r record) bool { return len(r["text"]) >= longText && copyOf(r) != "" }) {
		return
	}
	for _, r := range c.rows {
		if id := copyOf(r); id != "" {
			k.pair(r, id)
		}
	}
}
