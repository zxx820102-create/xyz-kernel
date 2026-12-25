package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	stdhash "hash"
	"slices"
	"time"
)

// forgetAsker answers "was this forgotten?" for many records in a row; nobody
// else looks into a forgottenSet. It is for one goroutine.
type forgetAsker struct {
	set            *forgottenSet
	byID, byDigest stdhash.Hash
	elsewhere      []*forgetAsker
}

// asker is for files that come in: what it knows is not taken into the vault,
// whether it was forgotten here or on a computer a backup came from.
func (s *forgottenSet) asker() *forgetAsker {
	a := s.hider()
	if s != nil {
		for _, other := range s.elsewhere {
			a.elsewhere = append(a.elsewhere, other.hider())
		}
	}
	return a
}

// hider is for what is in the vault already, and for what the person brings in
// knowing it: only what was forgotten here counts.
func (s *forgottenSet) hider() *forgetAsker {
	if s == nil {
		return &forgetAsker{}
	}
	return &forgetAsker{set: s, byID: hmac.New(sha256.New, s.idKey), byDigest: hmac.New(sha256.New, s.legacyKey)}
}

// has: forgotten under this ID (or name, see saidTag).
func (a *forgetAsker) has(id string) bool {
	at, _ := a.when(id)
	return at != "" || slices.ContainsFunc(a.elsewhere, func(o *forgetAsker) bool { return o.has(id) })
}

// when is the time of the receipt for this ID or name; "" without one. named:
// it also says which message it was.
func (a *forgetAsker) when(id string) (at string, named bool) {
	if a.set == nil {
		return "", false
	}
	mac := tagOf(a.byID, []byte(id))
	if at := a.set.ids[mac]; at != "" || len(a.set.digests) == 0 {
		return at, a.set.named[mac]
	}
	sum := sha256.Sum256([]byte(id))
	mac = tagOf(a.byDigest, []byte(hex.EncodeToString(sum[:])))
	return a.set.digests[mac], a.set.named[mac]
}

func tagOf(mac stdhash.Hash, input []byte) string {
	var tag [2 * sha256.Size]byte
	var sum [sha256.Size]byte
	mac.Reset()
	mac.Write(input)
	hex.Encode(tag[:], mac.Sum(sum[:0]))
	return string(tag[:])
}

// message is when for a record: by what it says of itself, else by its ID.
// another: its ID was forgotten, but as the ID of a different message, see apart.
func (a *forgetAsker) message(r record) (at string, another bool) {
	at, named := a.when(r["id"])
	if tag := saidTag(r); tag != "" && a.set != nil && a.set.tagged {
		if said, _ := a.when(tag); said != "" || named {
			return said, at != "" && said == ""
		}
	}
	return at, false
}

// refuses is for what a backup brings, saved there at the given time: forgotten
// on another computer whose receipt is here, and not taken up again since. Only
// a note can be: saying a chat message again makes a note of it.
func (a *forgetAsker) refuses(r record, saved time.Time) bool {
	return slices.ContainsFunc(a.elsewhere, func(o *forgetAsker) bool {
		at, _ := o.message(r)
		return at != "" && (r["role"] != "note" || !saved.After(forgetReceipt{Time: at}.at()))
	})
}

// mayMiss: r is a chat message that some receipt may mean without saying so:
// one of the two does not tell which message it is about.
func (a *forgetAsker) mayMiss(r record) bool {
	if r["role"] == "note" || a.set == nil {
		return false
	}
	if undated(r) && a.set.tagged || a.untraced(r) {
		return true
	}
	return slices.ContainsFunc(a.elsewhere, func(o *forgetAsker) bool { return o.mayMiss(r) })
}

// said: forgotten under any ID, by what the message says of itself.
func (a *forgetAsker) said(r record) bool {
	if slices.ContainsFunc(a.elsewhere, func(o *forgetAsker) bool { return o.said(r) }) {
		return true
	}
	return a.set != nil && a.set.tagged && saidTag(r) != "" && a.has(saidTag(r))
}

// record: forgotten under its ID or, for a message with a conversation and a
// time, under any other.
func (a *forgetAsker) record(r record) bool {
	_, dated := r.messageKey()
	return a.has(r["id"]) || (dated && a.said(r))
}

// untraced: some receipt names an old ID only, and was not written before this
// message: the message may be the one, under a number of its chat not known.
func (a *forgetAsker) untraced(r record) bool {
	if slices.ContainsFunc(a.elsewhere, func(o *forgetAsker) bool { return o.untraced(r) }) {
		return true
	}
	return a.set != nil && a.set.plainUntil != "" && r["time"] <= a.set.plainUntil
}
