package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

type examItem struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // "unrelated": the later sentence changes nothing, the earlier one is still the answer
	Old      string `json:"old"`
	OldDate  string `json:"old_date"`
	New      string `json:"new"`
	NewDate  string `json:"new_date"`
	Question string `json:"question"`
	Keyword  string `json:"keyword"`
	Synonyms string `json:"synonyms"`
}

func (it examItem) queries() []string { return []string{it.Keyword, it.Question, it.Synonyms} }

func loadExam(t *testing.T, name string) (items []examItem, rows []record) {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	said := func(text, day string) {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, withMeta(makeRecord("chatgpt", zeroSHA, text, "user", text), at, "", ""))
	}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var it examItem
		if err := json.Unmarshal(sc.Bytes(), &it); err != nil {
			t.Fatal(err)
		}
		items = append(items, it)
		said(it.Old, it.OldDate)
		said(it.New, it.NewDate)
	}
	return items, rows
}

// The recall exam: made-up people each said one thing and later another. One AI
// wrote the sentences and questions; others wrote the search words seeing only
// the questions and the tool description. It answers "did this change make
// search better or worse?" in well under a second.
//
// changed_mind.jsonl is the easy set: people name what they changed. In
// changed_mind_hard.jsonl they mostly do not (国庆带爸妈去云南 → 机票退了，订了青岛的
// 房子), and matching words cannot join the two: the low floors there are the open
// problem, not a pass mark. When a number rises, raise its floor; never lower
// one to get green. Small synthetic sets compare two versions; they say nothing
// about how often a real vault answers.
func TestRecallExam(t *testing.T) {
	arms := []string{"one keyword", "the question as asked", "several synonyms"}
	for _, exam := range []struct {
		file             string
		changed, settled [3]int // floors per arm: current answer found; unchanged fact found
	}{
		{file: "changed_mind.jsonl", changed: [3]int{12, 17, 27}},
		{file: "changed_mind_hard.jsonl", changed: [3]int{1, 1, 5}, settled: [3]int{5, 6, 13}},
	} {
		items, rows := loadExam(t, exam.file)
		dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{5}
		if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
			t.Fatal(err)
		}
		for arm, name := range arms {
			var changed, stale, settled int
			for _, it := range items {
				res, err := searchVaultDir(dir, key, it.queries()[arm], "", mcpSearchMaxPerCall)
				if err != nil {
					t.Fatal(err)
				}
				hasOld, hasNew := false, false
				for _, m := range res.Matches {
					hasOld, hasNew = hasOld || m.Text == it.Old, hasNew || m.Text == it.New
				}
				switch {
				case it.Kind == "unrelated" && hasOld:
					settled++
				case it.Kind != "unrelated" && hasNew:
					changed++
				case it.Kind != "unrelated" && hasOld:
					stale++
				}
			}
			t.Logf("%s, %s: current answer %d, only the outdated one %d, unchanged fact %d", exam.file, name, changed, stale, settled)
			if changed < exam.changed[arm] || settled < exam.settled[arm] {
				t.Errorf("%s, %s: found %d and %d, floors are %d and %d", exam.file, name, changed, settled, exam.changed[arm], exam.settled[arm])
			}
		}
	}
}

// keptExam is a vault with the hard set in it and every change kept; now leads
// from the old text to the ID of what counts now.
func keptExam(t *testing.T) (items []examItem, dir string, key [32]byte, now map[string]string) {
	t.Helper()
	items, rows := loadExam(t, "changed_mind_hard.jsonl")
	f, err := os.Open(filepath.Join("testdata", "changed_mind_kept.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	kept := map[string]string{}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var k struct{ ID, Kept string }
		if err := json.Unmarshal(sc.Bytes(), &k); err != nil {
			t.Fatal(err)
		}
		kept[k.ID] = k.Kept
	}
	dir, key = filepath.Join(t.TempDir(), "vault"), [32]byte{5}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 1000); err != nil {
		t.Fatal(err)
	}
	now = map[string]string{}
	for i, it := range items {
		if it.Kind == "unrelated" {
			continue
		}
		id, err := keepSentence(dir, key, "", kept[it.ID], []string{rows[2*i]["id"]}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(it.ID, err)
		}
		now[it.Old] = id
	}
	return items, dir, key, now
}

// The same hard set when every change was caught as it happened: a sentence
// written by an AI (changed_mind_kept.jsonl, made up like the rest), kept and
// tied to the entry it replaces. Words alone find 5 of 25 (above). It measures
// the path, not how often a real person or AI remembers to use it.
func TestRecallExamWhenChangesWereKept(t *testing.T) {
	items, dir, key, now := keptExam(t)
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	var found, stale, settled, wrong int
	for _, it := range items {
		var ids []string
		for _, m := range snap.search(it.Synonyms, "", mcpSearchMaxPerCall).Matches {
			ids = append(ids, m.ID)
		}
		hasNow := false
		for _, id := range snap.withCurrent(ids, mcpSearchMaxPerCall) {
			hasNow = hasNow || id == now[it.Old]
			if snap.byID[id]["text"] != it.Old {
				continue
			}
			marked := snap.current(id) != id
			switch {
			case it.Kind == "unrelated" && marked:
				wrong++
			case it.Kind == "unrelated":
				settled++
			case !marked || !hasNow: // the old one unmarked, or shown before what counts now
				stale++
			}
		}
		if hasNow {
			found++
		}
	}
	t.Logf("changes kept: what counts now %d of 25, outdated one taken as valid %d; unchanged fact %d of 15, wrongly marked %d", found, stale, settled, wrong)
	if found < 25 || stale > 0 || settled < 13 || wrong > 0 {
		t.Error("below the floor")
	}
}

// A person types one word, and it is often not the one that was said. The page
// also tries other words for the same thing (near_words.txt, written by someone
// who had not seen these questions). Of 70: words alone find 27. On 24 questions
// about one real vault, mostly about a project, it changed nothing either way.
func TestRecallExamWithOneWordOnThePage(t *testing.T) {
	items, dir, key, now := keptExam(t)
	easy, rows := loadExam(t, "changed_mind.jsonl")
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 1000); err != nil {
		t.Fatal(err)
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	found, first3, wordsOnly := 0, 0, 0
	for i, it := range append(items, easy...) {
		want := it.New
		if it.Kind == "unrelated" {
			want = it.Old
		} else if i < len(items) {
			want = snap.byID[now[it.Old]]["text"]
		}
		res, err := searchVaultContext(dir, key, searchOpts{Query: it.Keyword, ForPage: true})
		if err != nil {
			t.Fatal(err)
		}
		for at, m := range append(slices.Clone(res.Matches), res.Near...) {
			if m.Text != want {
				continue
			}
			found++
			if at < 3 {
				first3++
			}
			if at < len(res.Matches) {
				wordsOnly++
			}
		}
	}
	t.Logf("one word on the page: found %d of 70, %d in the first three; the words alone %d", found, first3, wordsOnly)
	if found < 44 || first3 < 43 {
		t.Error("below the floor")
	}
}
