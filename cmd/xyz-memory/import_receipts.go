package main

import (
	"cmp"
	"maps"
	"slices"
)

// lostRow is an incoming row that may have been forgotten under an old ID.
type lostRow struct {
	record
	chat            chat
	source          string // the label it had then
	old             *oldID
	expected        int // -1: newer than every chat known to have been in an old export
	from, maxOffset int
}

// searchReceipts is for messages forgotten with an older version when nothing
// of their chat is left in the vault to tell its old number: each row is tried
// with the numbers around the expected one, all rows one step further at a
// time, until the budget is spent. Rows that did not get through all numbers by
// then are counted in unsure and come in like new ones.
func (k *recogniser) searchReceipts(chats []chat) {
	var lost []lostRow
	for i, expected := range k.expected(chats) {
		c := chats[i]
		if _, ok := k.placed[c.seat]; ok {
			continue
		}
		from := max(0, expected)
		far := max(from, k.find.size[c.seat.file]+goneConvs-from)
		for _, r := range c.rows {
			if k.untraced(r) {
				source := cmp.Or(k.label[c.seat.file], r["source"])
				lost = append(lost, lostRow{r, c, source, k.seats[r["id"]].oldID(source, r), expected, from, far})
			}
		}
	}
	k.find.left = searchBudget
	left := slices.Clone(lost)
	for d := 0; len(left) > 0 && k.find.left >= 0; d++ {
		left = slices.DeleteFunc(left, func(t lostRow) bool {
			for _, n := range []int{t.from - d, t.from + d} {
				if n >= 0 && k.find.spend(t.old) && k.forgot.has(t.old.at(n)) && k.forgottenAs(t, n) {
					return true
				}
			}
			return d >= t.maxOffset && k.find.left >= 0
		})
	}
	k.unsure = len(left)
	k.lastLines(lost)
}

// forgottenAs: the receipt that fits t as number n is really t's. "cl:3:0 你好"
// fits the first line of many Claude chats, so there the whole chat must fit.
func (k *recogniser) forgottenAs(t lostRow, n int) bool {
	if !k.ownNode(k.seats[t.record["id"]]) {
		if !k.fits(t.chat, t.source, n).sure(t.chat.rows) {
			return false
		}
	}
	k.placed[t.chat.seat] = n
	k.forgetAs(t.record, t.old.at(n))
	return true
}

// lastLines looks at what forgottenAs could not decide: a Claude chat of one
// short sentence. It counts as forgotten only at the expected number, and only
// if no other chat is known to have been there.
func (k *recogniser) lastLines(lost []lostRow) {
	others := slices.Collect(maps.Values(k.placed))
	for _, t := range lost {
		if n := t.expected; len(t.chat.rows) == 1 && n >= 0 && !slices.Contains(others, n) && k.forgot.has(t.old.at(n)) {
			k.forgetAs(t.record, t.old.at(n))
		}
	}
}

// expected gives, for each chat, the old number it had if nothing moved between
// it and the nearest chat after it whose old number is known. New chats come in
// at the front, so one that would get a number below 0 is new: -1. With no such
// chat after it, the nearest before it is the guide.
func (k *recogniser) expected(chats []chat) []int {
	out := make([]int, len(chats))
	near, known := map[string]int{}, make([]bool, len(chats))
	walk := func(i int) {
		s := chats[i].seat
		if n, ok := k.placed[s]; ok {
			near[s.file] = n - s.conv
		}
		if d, ok := near[s.file]; ok && !known[i] {
			out[i], known[i] = max(-1, s.conv+d), true
		}
	}
	for i := len(chats) - 1; i >= 0; i-- {
		walk(i)
	}
	clear(near)
	for i := range chats {
		if walk(i); !known[i] {
			out[i] = chats[i].seat.conv
		}
	}
	return out
}
