package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The recall exam: 30 made-up people each said one thing and later changed
// their mind, in everyday words. One AI wrote the 60 sentences and questions,
// others wrote the search words seeing only the tool description, never the
// sentences. It answers "did this change make search better or worse?" in under
// a second. When a floor rises, raise it here; never lower one to get green.
// A small synthetic set: good for comparing two versions, not a promise about
// how often a real vault answers.
func TestRecallExam(t *testing.T) {
	type item struct {
		ID       string `json:"id"`
		Old      string `json:"old"`
		OldDate  string `json:"old_date"`
		New      string `json:"new"`
		NewDate  string `json:"new_date"`
		Question string `json:"question"`
		Keyword  string `json:"keyword"`
		Synonyms string `json:"synonyms"`
	}
	f, err := os.Open(filepath.Join("testdata", "changed_mind.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var items []item
	var rows []record
	said := func(text, day string) {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, withMeta(makeRecord("chatgpt", zeroSHA, text, "user", text), at, "", ""))
	}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var it item
		if err := json.Unmarshal(sc.Bytes(), &it); err != nil {
			t.Fatal(err)
		}
		items = append(items, it)
		said(it.Old, it.OldDate)
		said(it.New, it.NewDate)
	}
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{5}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct {
		name  string
		query func(item) string
		floor int
	}{
		{"one keyword", func(it item) string { return it.Keyword }, 12},
		{"the question as asked", func(it item) string { return it.Question }, 17},
		{"several synonyms", func(it item) string { return it.Synonyms }, 27},
	} {
		found, stale := 0, 0
		for _, it := range items {
			res, err := searchVaultDir(dir, key, arm.query(it), "", mcpSearchMaxPerCall)
			if err != nil {
				t.Fatal(err)
			}
			hasOld, hasNew := false, false
			for _, m := range res.Matches {
				hasOld, hasNew = hasOld || m.Text == it.Old, hasNew || m.Text == it.New
			}
			if hasNew {
				found++
			} else if hasOld {
				stale++
			}
		}
		t.Logf("%s: current answer found %d/%d, only the outdated one %d", arm.name, found, len(items), stale)
		if found < arm.floor {
			t.Errorf("%s: current answer found %d times, floor is %d", arm.name, found, arm.floor)
		}
	}
}
