package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"strings"
)

// apart gives a backup's record a new ID when another message is stored here
// under the one it has: until v1.0.0-alpha.6 a Claude message was only "the 3rd
// of the 2nd chat" of some export, and on another computer that is another
// chat. The same goes for an ID whose receipt here is about another message.
// The new ID covers what the message says of itself, so bringing the same
// backup in again finds it. A change that names the old ID is written anew with
// the new one; its own ID covers its text, so changes of that change follow.
func (h ingestHow) apart(snap *vaultSnapshot, incoming []record) []record {
	if h.from == nil {
		return incoming
	}
	forgot := snap.forgotten.hider()
	moved := map[string]string{} // short ID there -> short ID here
	put := func(i int, r record) {
		was := h.original(incoming[i])
		h.was[r["id"]] = was
		for _, id := range []string{was["id"], incoming[i]["id"]} {
			moved[id[:shortIDLen]] = r["id"][:shortIDLen]
		}
		incoming[i] = r
	}
	for i, r := range incoming {
		prev, stored := snap.byID[r["id"]]
		if !stored {
			prev, stored = snap.twins[r["id"]]
		}
		_, same := mergeRecords(prev, r)
		if _, another := forgot.message(r); !another && (!stored || same) {
			continue
		}
		c := maps.Clone(r)
		raw, _ := json.Marshal([]string{schema, "apart", r["source"], r["conv"], r["time"], r["role"], r["text"]})
		sum := sha256.Sum256(raw)
		c["id"] = hex.EncodeToString(sum[:])
		put(i, c)
	}
	for again := len(moved) > 0; again; {
		again = false
		for i, r := range incoming {
			if text := renamed(r, moved); text != r["text"] {
				c := keptRecord(text)
				put(i, c)
				again = true
			}
		}
	}
	return incoming
}

// renamed is the text of a change with every ID it names that moved replaced.
func renamed(r record, moved map[string]string) string {
	_, replaces := parseUpdate(r)
	text := r["text"]
	at := strings.LastIndexByte(text, '\n') + 1
	for _, old := range replaces {
		if now, ok := moved[old]; ok {
			text = text[:at] + strings.Replace(text[at:], " id:"+old, " id:"+now, 1)
		}
	}
	return text
}
