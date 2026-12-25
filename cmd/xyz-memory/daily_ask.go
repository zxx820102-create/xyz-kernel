package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Once a day the page shows one short note the person wrote a while ago and
// asks whether it still holds. A change of mind that nobody writes down cannot
// be found later, and an entry that nobody confirms may be right or years out of
// date. The answers are kept next to the vault, sealed with its key: which note
// (its short ID), when, and what was said, never the note itself.
const (
	askedFile   = ".xyz-asked"
	dailyMaxLen = 300                 // characters; a page of a diary is not a statement to confirm
	dailyAfter  = 3 * 24 * time.Hour  // a note younger than this is not asked about
	dailyLater  = 7 * 24 * time.Hour  // put off: ask again after this
	dailyAgain  = 30 * 24 * time.Hour // confirmed: ask again after this, then after twice as long, and so on
)

// soonStale are words of plans and of how things stand right now. Notes that
// hold one are asked about first. Candidate list (候选).
var soonStale = []string{
	"打算", "准备", "计划", "现在", "目前", "还没", "暂时", "下周", "下个月", "明天", "正在", "最近", "这周", "这个月", "以后", "每天", "每周", "要去", "想去", "想要", "决定",
	"plan to", "going to", "right now", "currently", "not yet", "next week", "next month", "tomorrow", "every day", "decided",
}

// errChangedSince: candidate wording (候选措辞).
var errChangedSince = errors.New("这条后来改过了，没有记成还算数。 / This one was changed since; it was not marked as still holding.")

type askedNote struct {
	ID    string `json:"id"` // short
	At    string `json:"at"`
	Still int    `json:"still"`          // how often it was confirmed
	Held  string `json:"held,omitempty"` // when it was last confirmed; putting a question off is not an answer
}

type askedState struct {
	Off     bool        `json:"off,omitempty"`
	Day     string      `json:"day,omitempty"` // the last day a question was answered or put off
	Still   int         `json:"still"`
	Changed int         `json:"changed"`
	Notes   []askedNote `json:"notes"`
}

// loadAsked: a file that cannot be read counts as no answers yet; the worst that
// follows is a question asked twice.
func loadAsked(vault string, key [32]byte) (s askedState) {
	raw, err := openMemory(filepath.Join(vault, askedFile), key)
	if err != nil || json.Unmarshal(raw, &s) != nil {
		return askedState{}
	}
	return s
}

func (s askedState) save(vault string, key [32]byte) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return errPublish
	}
	return replaceReceipt(vault, key, filepath.Join(vault, askedFile), raw, false)
}

func (s askedState) note(id string) askedNote {
	if i := slices.IndexFunc(s.Notes, func(n askedNote) bool { return n.ID == id[:shortIDLen] }); i >= 0 {
		return s.Notes[i]
	}
	return askedNote{ID: id[:shortIDLen]}
}

// confirmed is the day the person last said that the entry still holds, or "".
func (s askedState) confirmed(id string) string {
	n := s.note(id)
	at, err := time.Parse(timeLayout, n.Held)
	if err != nil {
		return ""
	}
	return at.In(searchLoc).Format(time.DateOnly)
}

func (n askedNote) due(now time.Time) bool {
	at, err := time.Parse(timeLayout, n.At)
	if err != nil {
		return true // never asked
	}
	wait := dailyLater
	if n.Still > 0 && n.Held == n.At {
		wait = dailyAgain << min(n.Still-1, 6)
	}
	return now.Sub(at) >= wait
}

// pick chooses today's note: one the person wrote, short, not replaced, not
// new. First those that speak of plans, then those never asked about, then the
// oldest.
func (s askedState) pick(snap *vaultSnapshot, now time.Time) string {
	if s.Off || s.Day == now.In(searchLoc).Format(time.DateOnly) {
		return ""
	}
	best, bestRank, bestAt := "", 0, time.Time{}
	for _, id := range snap.order {
		r := snap.byID[id]
		at, dated := snap.timeOf(id)
		if r["role"] != "note" || !dated || now.Sub(at) < dailyAfter || utf8.RuneCountInString(r["text"]) > dailyMaxLen || snap.current(id) != id {
			continue
		}
		n := s.note(id)
		if !n.due(now) {
			continue
		}
		rank, low := 1, strings.ToLower(r["text"])
		if slices.ContainsFunc(soonStale, func(w string) bool { return strings.Contains(low, w) }) {
			rank += 2
		}
		if n.At == "" {
			rank++
		}
		if rank > bestRank || (rank == bestRank && at.Before(bestAt)) {
			best, bestRank, bestAt = id, rank, at
		}
	}
	return best
}

// answer notes what the person said about id: "still", "changed" or "later".
func (s *askedState) answer(id, said string, now time.Time) {
	s.Day = now.In(searchLoc).Format(time.DateOnly)
	if said == "still" && s.confirmed(id) == s.Day {
		return // pressed twice, or on two pages
	}
	n := s.note(id)
	n.At = now.UTC().Format(timeLayout)
	switch said {
	case "still":
		n.Still++
		n.Held = n.At
		s.Still++
	case "changed":
		n.Still, n.Held = 0, ""
		s.Changed++
	}
	s.Notes = slices.DeleteFunc(s.Notes, func(o askedNote) bool { return o.ID == n.ID })
	s.Notes = append(s.Notes, n)
}

// prune drops what was said about entries that were forgotten since.
func (s *askedState) prune(snap *vaultSnapshot) {
	here := map[string]bool{}
	for id := range snap.byID {
		here[id[:shortIDLen]] = true
	}
	s.Notes = slices.DeleteFunc(s.Notes, func(n askedNote) bool { return !here[n.ID] })
}

// forgetAsked takes what was said about a forgotten entry out of the file.
func forgetAsked(vault string, key [32]byte, id string) error {
	s := loadAsked(vault, key)
	n := len(s.Notes)
	if s.Notes = slices.DeleteFunc(s.Notes, func(o askedNote) bool { return o.ID == id[:shortIDLen] }); len(s.Notes) == n {
		return nil
	}
	return s.save(vault, key)
}

// handleStudioDaily: GET gives today's question, if there is one, and how the
// earlier ones were answered; POST is the answer, or turns the question on or off.
func handleStudioDaily(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		post := r.Method == http.MethodPost
		method := http.MethodGet
		if post {
			method = http.MethodPost
		}
		if !requireStudioAuth(w, r, method, token) || (post && !studioSameOriginJSON(w, r)) {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		snap, err := defaultVaultCache.snapshot(dir, key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		state := loadAsked(dir, key)
		if post {
			var req struct {
				ID, Answer string
				Off        *bool
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req) != nil ||
				(req.Off == nil && (snap.byID[req.ID] == nil || !slices.Contains([]string{"still", "changed", "later"}, req.Answer))) {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if req.Off == nil && req.Answer == "still" && snap.current(req.ID) != req.ID {
				http.Error(w, errChangedSince.Error(), http.StatusConflict)
				return
			}
			if req.Off != nil {
				state.Off = *req.Off
			} else {
				state.answer(req.ID, req.Answer, time.Now())
			}
			state.prune(snap)
			if err := state.save(dir, key); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		out := map[string]any{"off": state.Off, "still": state.Still, "changed": state.Changed}
		if id := state.pick(snap, time.Now()); id != "" {
			out["item"] = searchOpts{}.item(snap, id, "")
		}
		writeStudioJSON(w, out)
	}
}
