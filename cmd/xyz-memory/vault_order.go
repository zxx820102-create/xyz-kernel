package main

import (
	"cmp"
	"slices"
	"sort"
	"time"
)

// orderConversationsByTime puts the records of one conversation (same conv and
// the same source file, each with a time) in the order they were written. Two
// exports of one conversation stay two groups: mixing them would cut each in
// half. A record whose time was added later by a re-import still sits where an
// older version stored it, in random node-ID order. Only the slots those records
// already hold are reused, so everything else keeps its place; equal times keep
// their stored order.
func (s *vaultSnapshot) orderConversationsByTime() {
	slots := map[string][]int{}
	for i, id := range s.order {
		r := s.byID[id]
		if _, err := time.Parse(timeLayout, r["time"]); err == nil && r["conv"] != "" {
			key := r["conv"] + "\x00" + r["source_sha256"]
			slots[key] = append(slots[key], i)
		}
	}
	parts := map[string][][]string{}
	for _, at := range slots {
		ids := make([]string, len(at))
		for n, i := range at {
			ids[n] = s.order[i]
		}
		sort.SliceStable(ids, func(a, b int) bool { return s.byID[ids[a]]["time"] < s.byID[ids[b]]["time"] })
		for n, i := range at {
			s.order[i] = ids[n]
			s.seq[ids[n]] = i
		}
		conv := s.byID[ids[0]]["conv"]
		parts[conv] = append(parts[conv], ids)
	}
	s.joinContinued(parts)
}

// joinContinued puts what a later export added to a conversation right behind
// the part stored earlier. Only a part that starts after the other has ended is
// a continuation; two copies of the same messages stay apart.
func (s *vaultSnapshot) joinContinued(parts map[string][][]string) {
	follows, moved := map[string][]string{}, map[string]bool{}
	for _, ps := range parts {
		slices.SortFunc(ps, func(a, b []string) int {
			return cmp.Or(cmp.Compare(s.byID[a[0]]["time"], s.byID[b[0]]["time"]), cmp.Compare(s.seq[a[0]], s.seq[b[0]]))
		})
		end := ps[0][len(ps[0])-1]
		for _, p := range ps[1:] {
			if s.byID[p[0]]["time"] <= s.byID[end]["time"] {
				continue
			}
			follows[end] = p
			for _, id := range p {
				moved[id] = true
			}
			end = p[len(p)-1]
		}
	}
	if len(moved) == 0 {
		return
	}
	order := make([]string, 0, len(s.order))
	for _, id := range s.order {
		if moved[id] {
			continue
		}
		order = append(order, id)
		for next := follows[id]; next != nil; next = follows[next[len(next)-1]] {
			order = append(order, next...)
		}
	}
	s.order = order
	for i, id := range order {
		s.seq[id] = i
	}
}
