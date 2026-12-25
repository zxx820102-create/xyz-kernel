package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxKeptSentence = 4 << 10 // characters, when the person edits or writes it

// Candidate wording (候选措辞).
var (
	errKeptSentence = errors.New("这句是空的，或者太长，先没有存。 / The sentence is empty or too long; nothing was saved.")
	errKeptGone     = errors.New("这一条已经不在了，可能在别的页面处理过。没有存。 / This one is no longer here; it may have been handled on another page. Nothing was saved.")
)

// proposalView is a waiting proposal with the entries it would replace, as they
// stand in the vault now. Entries forgotten since are simply not there. When the
// AI named none, which happens often, Maybe holds the closest entries for the
// person to tick; nothing is replaced without that.
type proposalView struct {
	ID       string            `json:"id"`
	Text     string            `json:"text"`
	At       string            `json:"at"`
	Replaces []vaultSearchItem `json:"replaces"`
	Maybe    []vaultSearchItem `json:"maybe,omitempty"`
}

const maybeReplaced = 3

func waitingProposals(dir string, key [32]byte) ([]proposalView, error) {
	waiting, err := listProposals(dir, key)
	if err != nil {
		return nil, err
	}
	out := []proposalView{}
	if len(waiting) == 0 {
		return out, nil
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return nil, err
	}
	for _, p := range waiting {
		v := proposalView{ID: p.ID, Text: p.Text, At: p.At, Replaces: []vaultSearchItem{}}
		for _, id := range p.Replaces {
			if id = snap.shown(id); snap.byID[id] != nil {
				v.Replaces = append(v.Replaces, searchOpts{}.item(snap, id, ""))
			}
		}
		if len(v.Replaces) == 0 {
			for _, m := range snap.search(p.Text, "", maybeReplaced).Matches {
				if snap.current(m.ID) == m.ID {
					v.Maybe = append(v.Maybe, searchOpts{}.item(snap, m.ID, ""))
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// keepSentence is the person pressing Keep, on a proposal (id set) or on a change
// they wrote themselves. replaces is what they left ticked, whatever the AI had
// named. It is the only way a proposal becomes a memory.
func keepSentence(dir string, key [32]byte, id, text string, replaces []string, now time.Time) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if n := utf8.RuneCountInString(text); n == 0 || n > maxKeptSentence {
		return "", errKeptSentence
	}
	if id != "" {
		if _, err := openProposal(dir, key, id); err != nil {
			return "", errKeptGone
		}
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return "", err
	}
	if replaces, err = resolveIDs(snap, snap.shownRefs(replaces)); err != nil {
		return "", errKeptGone // an entry it replaces was forgotten a moment ago
	}
	note := datedNote(text, now.In(searchLoc).Format(time.DateOnly), replaces)
	row := keptRecord(note)
	if _, err := ingestRecords(dir, key, []record{row}, maxRecords, true); err != nil {
		return "", err
	}
	if id != "" {
		return row["id"], dropProposal(dir, id)
	}
	return row["id"], nil
}

// retoldAfterForget returns the start of every later change that still says what
// the forgotten entry said. ids: see retelling.
func retoldAfterForget(dir string, key [32]byte, ids ...string) (heads []string) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return nil
	}
	for _, other := range snap.retelling(ids...) {
		heads = append(heads, textHead(sentenceOf(snap.byID[other]), laterHead))
	}
	return heads
}

// replacedBy lists the entries that id, a change of mind, had replaced.
func replacedBy(dir string, key [32]byte, id string) (ids []string) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil || snap.byID[id] == nil {
		return nil
	}
	_, short := parseUpdate(snap.byID[id])
	ids, _ = resolveIDs(snap, snap.shownRefs(short))
	return ids
}

// countsAgain returns the start of those that nothing replaces any more, now
// that the change is forgotten.
func countsAgain(dir string, key [32]byte, ids []string) (heads []string) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return nil
	}
	for _, id := range ids {
		if snap.byID[id] != nil && snap.current(id) == id {
			heads = append(heads, textHead(sentenceOf(snap.byID[id]), laterHead))
		}
	}
	return heads
}

// handleStudioProposals: GET lists what waits; POST {"action":"save"|"drop"} is
// the person's decision, behind the same token and same-origin gate as every
// other write.
func handleStudioProposals(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			decideProposal(mu, dir, key, token, w, r)
			return
		}
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		items, err := waitingProposals(dir, key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeStudioJSON(w, map[string]any{"items": items})
	}
}

func decideProposal(mu *sync.Mutex, dir string, key [32]byte, token string, w http.ResponseWriter, r *http.Request) {
	if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
		return
	}
	var req struct {
		Action   string   `json:"action"`
		ID       string   `json:"id"`
		Text     string   `json:"text"`
		Replaces []string `json:"replaces"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil || (req.Action != "save" && req.Action != "drop") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	mu.Lock()
	defer mu.Unlock()
	saved, err := "", error(nil)
	if req.Action == "drop" {
		err = dropProposal(dir, req.ID)
	} else {
		saved, err = keepSentence(dir, key, req.ID, req.Text, req.Replaces, time.Now())
	}
	switch {
	case errors.Is(err, errKeptSentence), errors.Is(err, errUnknown):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, errKeptGone):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	default:
		writeStudioJSON(w, map[string]string{"saved": saved})
	}
}
