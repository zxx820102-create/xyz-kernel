package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Two exams nobody had seen when the program was first held against them. One AI
// made up what people said in passing and how they would ask for it months
// later; another, seeing only the questions, typed what it would type. Both
// were kept from the program and from each other. In other_words.jsonl the
// questions avoid every word that was said: by the words alone 45, 57 and 2 of
// 120 are found. In asked_naturally.jsonl people ask as they would: 127, 133
// and 134 of 150. Now that they have been seen they only guard against losing
// ground: raise a floor when a number rises, never lower one. A whole question
// gets a list of ten; with one of fifty it found 106 and 149, but nobody reads
// that far.
func TestOtherWordsExam(t *testing.T) {
	type item struct{ ID, Said, Question, One, Short string }
	type floor struct{ found, first3 int }
	for file, floors := range map[string][3]floor{
		"other_words.jsonl":     {{92, 89}, {110, 101}, {98, 80}},
		"asked_naturally.jsonl": {{142, 141}, {148, 146}, {147, 144}},
	} {
		f, err := os.Open(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var items []item
		var rows []record
		for sc := bufio.NewScanner(f); sc.Scan(); {
			var it item
			if err := json.Unmarshal(sc.Bytes(), &it); err != nil {
				t.Fatal(err)
			}
			items = append(items, it)
			rows = append(rows, makeRecord("text", zeroSHA, it.ID, "note", it.Said))
		}
		dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{5}
		if _, _, _, err := ingestRecordsToDir(dir, key, rows, 1000); err != nil {
			t.Fatal(err)
		}
		for arm, typed := range []func(item) (string, string){
			func(it item) (string, string) { return "one word", it.One },
			func(it item) (string, string) { return "a few words", it.Short },
			func(it item) (string, string) { return "the whole question", it.Question },
		} {
			found, first3, name := 0, 0, ""
			for _, it := range items {
				var q string
				name, q = typed(it)
				res, err := searchVaultContext(dir, key, searchOpts{Query: q, ForPage: true})
				if err != nil {
					t.Fatal(err)
				}
				at := slices.IndexFunc(append(slices.Clone(res.Matches), res.Near...), func(m vaultSearchItem) bool { return m.Text == it.Said })
				if at >= 0 {
					found++
				}
				if at >= 0 && at < 3 {
					first3++
				}
			}
			t.Logf("%s, %s: found %d of %d, %d in the first three", file, name, found, len(items), first3)
			if found < floors[arm].found || first3 < floors[arm].first3 {
				t.Errorf("%s, %s: below the floor of %d and %d", file, name, floors[arm].found, floors[arm].first3)
			}
		}
	}
}

func TestWordsThatMeanNearlyTheSame(t *testing.T) {
	s := senses()
	if s == nil {
		t.Fatal("word_vectors.bin cannot be read")
	}
	near := func(a, b string) float64 {
		_, x, ok1 := s.query(a)
		_, y, ok2 := s.query(b)
		if !ok1 || !ok2 || len(x) != 1 || len(y) != 1 {
			t.Fatalf("%s, %s: not known", a, b)
		}
		return s.between(x[0], y[0])
	}
	for _, p := range [][3]string{{"芫荽", "香菜", "保险"}, {"善款", "捐款", "跑步"}, {"住处", "住所", "手机"}, {"着装", "衣服", "医院"}, {"月租", "包月", "孩子"}} {
		if a, b := near(p[0], p[1]), near(p[0], p[2]); a < 0.4 || a < b+0.3 {
			t.Errorf("%s: %s %.2f, %s %.2f", p[0], p[1], a, p[2], b)
		}
	}
	// Nothing in it that a sentence could be about: no guess.
	for _, q := range []string{"", "hello world", "？？？"} {
		if _, _, ok := s.query(q); ok {
			t.Errorf("%q was given a meaning", q)
		}
	}
}

// A file that is cut short, or is something else, turns this off and breaks nothing.
func TestDamagedWordVectors(t *testing.T) {
	big := append([]byte{}, wordVectorsFile[:len(senseMagic)+12]...)
	for i := len(senseMagic); i < len(big); i++ {
		big[i] = 0xff
	}
	for name, b := range map[string][]byte{
		"empty": nil, "cut": wordVectorsFile[:len(wordVectorsFile)/2], "short": wordVectorsFile[:9], "other": []byte("PK\x03\x04 something else"), "huge numbers": big,
	} {
		if readWordVectors(b) != nil {
			t.Errorf("%s: taken for word vectors", name)
		}
	}
	old := senses
	defer func() { senses = old }()
	senses = func() *wordSense { return nil }
	if m, _ := nearTexts(t, []string{"早上改喝咖啡了", "冰箱坏了"}, "咖啡", nil); len(m) != 1 {
		t.Errorf("%v", m)
	}
}

// A whole question: the entry that has the words stays first, the ones that
// mean the same come in turn with the chance matches, and none is shown twice.
func TestQuestionByWordsAndByMeaning(t *testing.T) {
	texts := []string{"芫荽现在能吃一点了，牛肉面里放着挺香", "周末要不要去爬山，看天气", "这件外套要不要退", "要不要报那个班还没想好"}
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{6}
	var rows []record
	for _, s := range texts {
		rows = append(rows, makeRecord("text", zeroSHA, s, "note", s))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	res, err := searchVaultContext(dir, key, searchOpts{Query: "点外卖的时候香菜要不要放", ForPage: true, Context: 100})
	if err != nil || !res.Mixed || len(res.Near) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	at := slices.IndexFunc(res.Matches, func(m vaultSearchItem) bool { return m.Text == texts[0] })
	if at < 0 || at > 1 {
		t.Errorf("the one that means it is at %d", at)
	}
	if !slices.ContainsFunc(res.Matches[at].Snippet, func(s searchSpan) bool { return s.H && s.T == "芫荽" }) {
		t.Errorf("why it is there is not marked: %+v", res.Matches[at].Snippet)
	}
	seen := map[string]bool{}
	for _, m := range res.Matches {
		if seen[m.ID] {
			t.Errorf("twice: %s", m.Text)
		}
		seen[m.ID] = true
	}
	// Asked for in its own words, an entry comes first and nothing is mixed in.
	if res, err := searchVaultContext(dir, key, searchOpts{Query: "这件外套要不要退", ForPage: true}); err != nil || res.Mixed || res.Matches[0].Text != texts[2] {
		t.Errorf("%+v %v", res, err)
	}
	// Only the page does this: an AI and the terminal search as before.
	if res, err := searchVaultContext(dir, key, searchOpts{Query: "点外卖的时候香菜要不要放"}); err != nil || res.Mixed || len(res.Near) != 0 {
		t.Errorf("%+v %v", res, err)
	}
}

// Asked in the very words of an entry that was replaced: what counts now, then
// the entry itself, and nothing in between.
func TestReplacedEntryAskedInItsOwnWords(t *testing.T) {
	items, dir, key, now := keptExam(t)
	n := 0
	for _, it := range items {
		if it.Kind == "unrelated" {
			continue
		}
		res, err := searchVaultContext(dir, key, searchOpts{Query: it.Old, ForPage: true})
		if err != nil {
			t.Fatal(err)
		}
		if n++; len(res.Matches) < 2 || res.Mixed || !res.Sure || res.Matches[0].ID != now[it.Old] || res.Matches[1].Text != it.Old {
			t.Errorf("%s: mixed %v, sure %v", it.Old, res.Mixed, res.Sure)
		}
	}
	if n != 25 {
		t.Errorf("only %d asked", n)
	}
}

// Other words are kept behind a line only when every word asked for was found.
func TestSureOnlyWhenEveryWordIsThere(t *testing.T) {
	texts := []string{"奶奶的假牙泡在蓝色搪瓷杯里", "快递放在门口的柜子里"}
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{6}
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{makeRecord("text", zeroSHA, "a", "note", texts[0]), makeRecord("text", zeroSHA, "b", "note", texts[1])}, 100); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]bool{"假牙": true, "假牙 杯里": true, "假牙 清洗": false, "芫荽": false} {
		if res, err := searchVaultContext(dir, key, searchOpts{Query: q, ForPage: true}); err != nil || res.Sure != want {
			t.Errorf("%s: %v %v", q, res.Sure, err)
		}
	}
}

// A list that holds both kinds is short, and the dates the person picked hold
// for what replaced an entry too.
func TestMixedListIsShortAndKeepsToTheDates(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{6}
	var rows []record
	for i, day := range []string{"2026-11-05", "2026-11-20", "2026-12-03"} {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		for j := range 12 {
			s := []string{"芫荽现在能吃一点了", "要不要去爬山看天气", "外卖的袋子攒了一堆"}[j%3] + strings.Repeat("，又说了一遍", i*12+j)
			rows = append(rows, withMeta(makeRecord("chatgpt", zeroSHA, s, "user", s), at, "", ""))
		}
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := keepSentence(dir, key, "", "芫荽又不吃了", []string{rows[0]["id"]}, time.Now()); err != nil {
		t.Fatal(err)
	}
	o := searchOpts{Query: "点外卖的时候香菜要不要放", ForPage: true}
	res, err := searchVaultContext(dir, key, o)
	if err != nil || !res.Mixed || len(res.Matches) > nearAll {
		t.Fatalf("mixed %v, %d entries, %v", res.Mixed, len(res.Matches), err)
	}
	o.From, o.To = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, q := range []string{o.Query, "香菜"} {
		o.Query = q
		if res, err = searchVaultContext(dir, key, o); err != nil || len(res.Matches)+len(res.Near) == 0 {
			t.Fatalf("%s: %+v %v", q, res, err)
		}
		for _, m := range append(res.Matches, res.Near...) {
			if !strings.HasPrefix(m.Time, "2026-11") {
				t.Errorf("%s: %s is from %s", q, m.Text, m.Time)
			}
		}
	}
}

// What was worked out for a forgotten entry goes with it; a new note is added
// without reading the others again.
func TestSentencesAreCarriedOver(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{6}
	a, b := makeRecord("text", zeroSHA, "a", "note", "早上改喝咖啡了"), makeRecord("text", zeroSHA, "b", "note", "冰箱坏了")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{a, b}, 100); err != nil {
		t.Fatal(err)
	}
	look := func() *senseCache {
		if _, err := searchVaultContext(dir, key, searchOpts{Query: "饮品", ForPage: true}); err != nil {
			t.Fatal(err)
		}
		snap, err := defaultVaultCache.snapshot(dir, key)
		if err != nil {
			t.Fatal(err)
		}
		return snap.sense
	}
	before := look()
	if len(before.entries) != 2 {
		t.Fatalf("%d entries", len(before.entries))
	}
	c := makeRecord("text", zeroSHA, "c", "note", "外婆爱喝茶")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{c}, 100); err != nil {
		t.Fatal(err)
	}
	if after := look(); after != before || len(after.entries) != 3 {
		t.Error("everything was read again for one new note")
	}
	if n, err := forgetRecord(dir, key, a["id"]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if after := look(); after.entries[a["id"]] != nil || after.entries[b["id"]] == nil {
		t.Error("the forgotten entry is still there")
	}
}
