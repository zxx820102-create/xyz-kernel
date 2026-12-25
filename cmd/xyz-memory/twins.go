package main

import (
	"errors"
	"maps"
	"slices"
)

// Until v1.0.0-alpha.6, importing a newer export stored every message again
// under a new ID. A vault that went through this holds each sentence twice.
// Copies that agree on conversation, second, speaker, source and text are one
// message: they are read as one. Nothing is deleted for it.
type messageKey struct{ conv, time, source, role, text string }

func (r record) messageKey() (messageKey, bool) {
	return messageKey{r["conv"], r["time"], r["source"], r["role"], r["text"]}, r["conv"] != "" && r["time"] != ""
}

// shown is the ID the message is shown under; any other ID comes back as it is.
func (s *vaultSnapshot) shown(id string) string {
	if first, ok := s.twinOf[id]; ok {
		return first
	}
	return id
}

// holds: the message with this ID is in the vault, shown or as a twin.
func (s *vaultSnapshot) holds(id string) bool { return s.byID[s.shown(id)] != nil }

// records lists everything in the vault that was not forgotten, twins last.
// Whatever copies a vault takes them along: a change may name either ID.
func (s *vaultSnapshot) records() []record {
	out := make([]record, 0, len(s.order)+len(s.twins))
	for _, id := range s.order {
		out = append(out, s.byID[id])
	}
	for _, id := range slices.Sorted(maps.Keys(s.twins)) {
		out = append(out, s.twins[id])
	}
	return out
}

// sameMessage lists every ID the message is stored under, the one shown last,
// so that a forget cut short leaves something to see and to forget again. For a
// message already forgotten these are the copies old volumes still hold.
func (s *vaultSnapshot) sameMessage(id string) []string {
	id = s.shown(id)
	out := []string{}
	for twin, first := range s.twinOf {
		if first == id {
			out = append(out, twin)
		}
	}
	if old := s.hiddenRows[id]; len(old) > 0 {
		key, ok := old[0].messageKey()
		for other, rows := range s.hiddenRows {
			if k, _ := rows[0].messageKey(); ok && other != id && k == key {
				out = append(out, other)
			}
		}
	}
	slices.Sort(out)
	return append(out, id)
}

// sameMessage without a vault that can be read: the ID stands for itself.
func sameMessage(dir string, key [32]byte, id string) []string {
	if snap, err := defaultVaultCache.snapshot(dir, key); err == nil {
		return snap.sameMessage(id)
	}
	return []string{id}
}

// resolveID finds which of ids a full or short ID stands for. The ID of a twin
// stands for the entry shown.
func (s *vaultSnapshot) resolveID(ids []string, ref string) (string, error) {
	id, err := resolveIDPrefix(slices.AppendSeq(slices.Clone(ids), maps.Keys(s.twinOf)), ref)
	var amb *idAmbiguous
	if errors.As(err, &amb) { // two IDs of one message are not two messages
		for i, c := range amb.cands {
			amb.cands[i] = s.shown(c)
		}
		slices.Sort(amb.cands)
		if amb.cands = slices.Compact(amb.cands); len(amb.cands) == 1 {
			return amb.cands[0], nil
		}
	}
	return s.shown(id), err
}

// shownRefs puts the entry shown in place of a reference to its twin.
func (s *vaultSnapshot) shownRefs(refs []string) []string {
	out := slices.Clone(refs)
	for i, ref := range refs {
		if id, err := s.resolveID(s.order, ref); err == nil {
			out[i] = id
		}
	}
	return out
}
