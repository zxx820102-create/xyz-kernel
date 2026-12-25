package main

// fit says how well a chat fits an old number: how many of its rows are stored
// or forgotten there, out of how many up to the last such row (chats only grow
// at the end), and the same for the long rows alone.
type fit struct{ found, reach, long, longs int }

// fitOf asks of each row whether it is there; tells=false leaves the row out.
func fitOf(rows []record, there func(r record) (hit, tells bool)) (f fit) {
	seen, longs := 0, 0
	for _, r := range rows {
		hit, tells := there(r)
		if !tells {
			continue
		}
		seen++
		long := 0
		if len(r["text"]) >= longText {
			long = 1
		}
		longs += long
		if hit {
			f = fit{f.found + 1, seen, f.long + long, longs}
		}
	}
	return f
}

// most of the rows, and of the long ones, are there.
func (f fit) most() bool { return f.found > 1 && 2*f.found >= f.reach && 2*f.long > f.longs }

// sure: all rows are there, two at least, or the one long row a chat has. A
// single "好的" may well stand at the same place in another chat, and so may a
// prompt that is used again and again.
func (f fit) sure(rows []record) bool {
	return f.found == f.reach && (f.found > 1 || (len(rows) == 1 && f.long > 0))
}

func (k *recogniser) fits(c chat, source string, n int) fit {
	return fitOf(c.rows, func(r record) (hit, tells bool) {
		old := k.seats[r["id"]].oldID(source, r)
		k.find.spend(old)
		id := old.at(n)
		// v1.0.0-alpha.6 gave the undated record of one Claude chat the time of a
		// message with the same words at the same place in another.
		prev, stored := k.at(id)
		return k.free(id, r) || k.forgot.has(id), !stored || agree(prev, r)
	})
}

// pairStrangers is for stored records without conversation or time that another
// program wrote (scripts/memory), whose IDs say nothing here: role, text and
// source must match, and most of the chat must be there, long sentences too.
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
	f := fitOf(c.rows, func(r record) (hit, tells bool) { return copyOf(r) != "", true })
	if !f.most() && !f.sure(c.rows) {
		return
	}
	for _, r := range c.rows {
		if id := copyOf(r); id != "" {
			k.pair(r, id)
		}
	}
}
