package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type examItem struct {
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
