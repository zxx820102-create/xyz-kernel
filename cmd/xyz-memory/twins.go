package main

import "slices"

// Until v1.0.0-alpha.6, importing a newer export stored every message again
// under a new ID. A vault that went through this holds each sentence twice.
// Copies that agree on conversation, second, speaker, source and text are one
// message: they are read as one. Nothing is deleted for it.
type messageKey struct{ conv, time, source, role, text string }

func (r record) messageKey() (messageKey, bool) {
	return messageKey{r["conv"], r["time"], r["source"], r["role"], r["text"]}, r["conv"] != "" && r["time"] != ""
}

// twin reports whether r repeats a message already read under another ID, and
// remembers which.
func (s *vaultSnapshot) twin(r record) bool {
	if _, known := s.twinOf[r["id"]]; known {
		return true
	}
	key, ok := r.messageKey()
	if !ok || s.byID[r["id"]] != nil {
		return false
	}
	first, repeated := s.firstOf[key]
	if repeated {
		s.twinOf[r["id"]] = first
	} else {
		s.firstOf[key] = r["id"]
	}
	return repeated
}

// holds: the message with this ID is in the vault, shown or as a twin.
func (s *vaultSnapshot) holds(id string) bool {
	_, twin := s.twinOf[id]
	return twin || s.byID[id] != nil
}

// sameMessage lists every ID the message is stored under, the one shown last,
// so that a forget cut short leaves something to see and to forget again.
func (s *vaultSnapshot) sameMessage(id string) []string {
	if first, ok := s.twinOf[id]; ok {
		id = first
	}
	var out []string
	for twin, first := range s.twinOf {
		if first == id {
			out = append(out, twin)
		}
	}
	slices.Sort(out)
	return append(out, id)
}
