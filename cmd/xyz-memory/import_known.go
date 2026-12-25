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
	also     map[string][]string  // incoming ID -> older stored copies of it, without conversation or time
	gone     map[string]bool      // incoming ID -> forgotten under another ID
	have     map[string]bool      // incoming ID -> part of a file already stored as one entry
	label    map[string]string    // file -> source its chats were once stored under
	numbered map[string]bool      // stored files whose IDs hold numbers that were worked out
	placed   map[seat]int         // old number of a conversation, by its seat in this import
	plain    bool                 // some stored chat record is undated
	forgot   *forgetAsker
	named    map[string]string // old ID a receipt was found by -> saidTag of the message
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

// undated: a chat record from v1.0.0-alpha.5 or before, or from scripts/memory.
func undated(r record) bool { return r["conv"] == "" && r["time"] == "" && r["role"] != "note" }

// agree: nothing says that a and b are two different messages.
func agree(a, b record) bool {
	for _, k := range []string{"conv", "time"} {
		if a[k] != "" && b[k] != "" && a[k] != b[k] {
			return false
		}
	}
	return true
}

func recognise(snap *vaultSnapshot, incoming []record, forgot *forgetAsker, seats []seatIndex) *recogniser {
	k := &recogniser{snap: snap, forgot: forgot, named: map[string]string{}, shared: map[seat]bool{}, copies: map[copyKey][]string{},
		done: map[string]bool{}, taken: map[string]bool{}, as: map[string]string{}, gone: map[string]bool{}, have: map[string]bool{}, also: map[string][]string{}, label: map[string]string{}, numbered: map[string]bool{}, placed: map[seat]int{},
		find: placeFinder{left: searchBudget, spare: spareSearches, size: map[string]int{}, shift: map[string][]int{}}}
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
		} else if k.forgot.has(id) {
			k.done[id] = true
		}
	}
	k.plain = slices.ContainsFunc(snap.order, func(id string) bool { return undated(snap.byID[id]) })
	if (len(snap.order) == 0 && snap.forgotten == nil) || (!k.plain && !slices.ContainsFunc(incoming, k.open)) {
		return k
	}
	k.indexCopies()
	k.pairByMarks(incoming)
	for _, r := range incoming {
		if k.open(r) && k.forgot.said(r) {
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
	case k.forgot.has(whole):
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
		if undated(r) {
			marks = append(marks, "")
		}
		for _, m := range marks {
			k.copies[keyOf(r, m)] = append(k.copies[keyOf(r, m)], id)
		}
	}
	for id, r := range k.snap.twins { // no row's copy, but it may tell the number of its chat
		k.taken[id] = true
		k.copies[keyOf(r, convMark(r))] = append(k.copies[keyOf(r, convMark(r))], id)
	}
}

func (k *recogniser) at(id string) (record, bool) {
	r, ok := k.snap.byID[id]
	if !ok {
		r, ok = k.snap.twins[id]
	}
	return r, ok
}

// pair settles r with a stored copy. An older copy of a row that has one already
// only gets its time and conversation, which shows that the two are one message.
func (k *recogniser) pair(r record, id string) {
	if k.open(r) {
		k.as[r["id"]], k.done[r["id"]] = id, true
	} else {
		k.also[r["id"]] = append(k.also[r["id"]], id)
	}
	k.taken[id] = true
	if plain := keyOf(r, ""); len(k.copies[plain]) > 0 {
		k.copies[plain] = slices.DeleteFunc(k.copies[plain], func(v string) bool { return v == id })
	}
}

func (k *recogniser) forget(id string) { k.gone[id], k.done[id] = true, true }

// forgetAs: r was forgotten under the ID old, which only an export can tell.
// Its receipt gets the message's own name, for whatever comes in later.
func (k *recogniser) forgetAs(r record, old string) {
	k.forget(r["id"])
	if tag := saidTag(r); tag != "" {
		k.named[old] = tag
	}
}

func (k *recogniser) untraced(r record) bool { return k.open(r) && k.forgot.untraced(r) }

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

// clue is what one stored file says about a chat: rows of the chat it holds.
type clue struct {
	chat
	file, source string
	rows         []record // the best few, best first
	all          int      // how many there were
	settled      bool     // every row of the chat has its copy; this is about more
	dated        bool     // the copies have a conversation, the same as the chat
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
	settled := !slices.ContainsFunc(c.rows, k.open)
	for _, r := range c.rows {
		var ids []string
		if r["conv"] != "" {
			ids = k.copies[keyOf(r, convMark(r))]
		}
		if plain := k.copies[keyOf(r, "")]; !k.gone[r["id"]] && len(plain) > 0 {
			ids = append(slices.Clone(ids), plain[:min(len(plain), 8)]...)
		}
		for _, id := range ids {
			prev, _ := k.at(id)
			if k.done[id] { // stored under the ID it has now, which holds no number
				continue
			}
			// Dated and undated apart: an ID with a number in it may be one file's
			// record that took its time and conversation from another's.
			dated := prev["conv"] != ""
			i := slices.IndexFunc(out, func(v clue) bool { return v.file == prev["source_sha256"] && v.dated == dated })
			if i < 0 {
				i = len(out)
				out = append(out, clue{chat: c, file: prev["source_sha256"], source: prev["source"], settled: settled, dated: dated})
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
		if slices.ContainsFunc(c.rows, func(r record) bool { return !k.gone[r["id"]] && len(k.copies[keyOf(r, "")]) > 0 }) {
			ask[i] = true
		}
		if slices.ContainsFunc(c.rows, k.untraced) { // its neighbours tell how far numbers moved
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
		// With nothing left to settle, short sentences are not worth many searches:
		// the numbers the other chats led to come first.
		weak := c.settled && len(c.rows[0]["text"]) < longText
		n, ok := k.number(c, weak)
		if !ok && weak && 2*c.all >= len(c.chat.rows) && k.find.spare > 0 {
			if n, ok = k.number(c, false); !ok {
				k.find.spare--
			}
		}
		if !ok {
			continue
		}
		k.find.found(c.seat, n)
		k.numbered[c.file], k.placed[c.seat], k.label[c.seat.file] = true, n, c.source
		for _, r := range c.chat.rows {
			id := k.seats[r["id"]].oldID(c.source, r).at(n)
			if k.free(id, r) && !k.taken[id] && !k.gone[r["id"]] {
				k.pair(r, id)
			} else if k.open(r) && k.forgot.has(id) {
				k.forgetAs(r, id)
			}
		}
	}
}

// number finds the n under which the clue's rows are stored. One hit on an own
// node ID or on the same conversation is proof. Otherwise the chat must fit:
// every row up to the last one found, or, if no number does that, most of them,
// the long ones too.
func (k *recogniser) number(c clue, usualOnly bool) (int, bool) {
	olds := make([]*oldID, len(c.rows))
	for i, r := range c.rows {
		olds[i] = k.seats[r["id"]].oldID(c.source, r)
	}
	nearly, ok := 0, false
	for n := range k.find.numbers(c.seat, usualOnly) {
		for i, r := range c.rows {
			if !k.find.spend(olds[i]) {
				return nearly, ok
			}
			id := olds[i].at(n)
			prev, stored := k.at(id)
			if !stored || prev["source_sha256"] != c.file || (prev["conv"] != "") != c.dated || !k.free(id, r) {
				continue
			}
			if c.dated || k.ownNode(k.seats[r["id"]]) {
				return n, true
			}
			switch f := k.fits(c.chat, c.source, n); {
			case f.sure(c.chat.rows) || (len(c.chat.rows) == 1 && k.find.usual(c.seat, n)):
				return n, true
			case !ok && f.most():
				nearly, ok = n, true
			}
		}
	}
	return nearly, ok
}

// free: the stored record can be r's copy. One with a conversation may already
// have its row: it still shows the number of the chat.
func (k *recogniser) free(id string, r record) bool {
	prev, ok := k.at(id)
	return ok && agree(prev, r) && (!k.taken[id] || prev["conv"] != "")
}
