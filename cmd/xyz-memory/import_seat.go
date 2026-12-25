package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	stdhash "hash"
	"iter"
	"slices"
	"strconv"
)

// Until v1.0.0-alpha.6 the ID of a chat message covered the number of its
// conversation inside the export file ("cg:3:<node>", "cl:3:5"). A later export
// has new chats in front, so every number moves and the same message got a new
// ID. IDs now cover the conversation's and the message's own IDs. A seat keeps
// what is needed to work out the ID an older version gave the same message.
type seat struct {
	file string // hash of the export file the message was read from
	conv int    // number of the conversation in that file, from 0
	kind string // "cg" (ChatGPT) or "cl" (Claude)
	node string // ChatGPT: the message's own node ID; Claude: its number in the conversation
	// whole is set for a part of a long file, and nothing else is: the ID an older
	// version gave the file as one entry (long_notes.go).
	whole string
}

// seatIndex holds the seat of every parsed chat message, by record ID. Parsers
// fill the one they are given; without one, only the records come back.
type seatIndex map[string]seat

// record makes the record of one chat message and notes its seat. msgID is
// the message's own ID; without it, or without a conversation ID, the ID falls
// back on the number the export gives.
func (s seat) record(source, role, text, conv, msgID string, seats []seatIndex) record {
	pos := fmt.Sprintf("%s:%d:%s", s.kind, s.conv, s.node)
	if convRe.MatchString(conv) { // holds no "/", so the two parts cannot run together
		pos = s.kind + "/" + conv + "/" + firstNonEmpty(msgID, "#"+s.node)
	}
	r := makeRecord(source, s.file, pos, role, text)
	for _, m := range seats {
		m[r["id"]] = s
	}
	return r
}

// oldID gives, for any number n, the ID an older version stored for one message
// of conversation n. It hashes the same bytes as makeRecord.
type oldID struct {
	head, tail []byte
	hash       stdhash.Hash
}

func (s seat) oldID(source string, r record) *oldID {
	part := func(v string) []byte { b, _ := json.Marshal(v); return b }
	head := slices.Concat([]byte("["), part(schema), []byte(","), part(source), []byte(`,"`+s.kind+":"))
	tail := bytes.Join([][]byte{part(s.node)[1:], part(r["role"]), part(r["text"])}, []byte(","))
	return &oldID{head: head, tail: slices.Concat([]byte(":"), tail, []byte("]")), hash: sha256.New()}
}

func (o *oldID) at(n int) string {
	var num [20]byte
	var sum [sha256.Size]byte
	o.hash.Reset()
	o.hash.Write(o.head)
	o.hash.Write(strconv.AppendInt(num[:0], int64(n), 10))
	o.hash.Write(o.tail)
	return hex.EncodeToString(o.hash.Sum(sum[:0]))
}

// A try of one old number costs about as much as hashing tryCost bytes plus the
// text: about a microsecond. searchBudget is some two million tries, two to
// three seconds; a variable so that a test can run out of it.
const tryCost = 1 << 10

var searchBudget = 3 << 30

// goneConvs: an old export may have held this many more chats than the new one.
const goneConvs = 500

const spareSearches = 50

// placeFinder proposes numbers a conversation may have had in an older export.
type placeFinder struct {
	left  int              // bytes still to be hashed in this step
	spare int              // searches that may still fail for chats with nothing left to settle
	size  map[string]int   // conversations per file
	shift map[string][]int // per file: old number minus new number, last found first
}

func (f *placeFinder) spend(o *oldID) bool {
	f.left -= tryCost + len(o.tail)
	return f.left >= 0
}

func (f *placeFinder) found(s seat, n int) {
	d := n - s.conv
	f.shift[s.file] = append([]int{d}, slices.DeleteFunc(f.shift[s.file], func(v int) bool { return v == d })...)
}

// usual: conversation n moved as far as some other one did.
func (f *placeFinder) usual(s seat, n int) bool {
	moved := f.shift[s.file]
	return slices.Contains(moved, n-s.conv) || (len(moved) == 0 && n == s.conv)
}

// numbers starts where the chats found before it moved to, and goes outward from
// there, unless only those numbers will do.
func (f *placeFinder) numbers(s seat, only bool) iter.Seq[int] {
	return func(yield func(int) bool) {
		mid, top := s.conv, f.size[s.file]+goneConvs
		if moved := f.shift[s.file]; len(moved) > 0 {
			mid = max(0, s.conv+moved[0])
			for _, d := range moved {
				if s.conv+d >= 0 && !yield(s.conv+d) {
					return
				}
			}
		}
		for d := 0; !only && (d <= mid || mid+d < top); d++ {
			if (d <= mid && !yield(mid-d)) || (d > 0 && mid+d < top && !yield(mid+d)) {
				return
			}
		}
	}
}
