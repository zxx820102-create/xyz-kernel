package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	stdhash "hash"
)

// forgetAsker answers "was this forgotten?" for many records in a row; nobody
// else looks into a forgottenSet. It is for one goroutine.
type forgetAsker struct {
	set            *forgottenSet
	byID, byDigest stdhash.Hash
}

// asker is for what comes in: what it knows is not taken into the vault.
func (s *forgottenSet) asker() *forgetAsker {
	if s == nil {
		return &forgetAsker{}
	}
	return &forgetAsker{s, hmac.New(sha256.New, s.idKey), hmac.New(sha256.New, s.legacyKey)}
}

// hider is for what is in the vault already: what it knows is not shown.
func (s *forgottenSet) hider() *forgetAsker { return s.asker() }

// has: forgotten under this ID (or name, see saidTag).
func (a *forgetAsker) has(id string) bool {
	if a.set == nil {
		return false
	}
	if tagIn(a.set.ids, a.byID, []byte(id)) {
		return true
	}
	if len(a.set.digests) == 0 {
		return false
	}
	var in [2 * sha256.Size]byte
	sum := sha256.Sum256([]byte(id))
	hex.Encode(in[:], sum[:])
	return tagIn(a.set.digests, a.byDigest, in[:])
}

func tagIn(tags map[string]bool, mac stdhash.Hash, input []byte) bool {
	var tag [2 * sha256.Size]byte
	var sum [sha256.Size]byte
	mac.Reset()
	mac.Write(input)
	hex.Encode(tag[:], mac.Sum(sum[:0]))
	return tags[string(tag[:])]
}

// said: forgotten under any ID, by what the message says of itself.
func (a *forgetAsker) said(r record) bool {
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
	return a.set != nil && a.set.plainUntil != "" && r["time"] <= a.set.plainUntil
}
