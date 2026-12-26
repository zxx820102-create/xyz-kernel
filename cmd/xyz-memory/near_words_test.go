package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The list is data: every line has to be one the program can use.
func TestNearWordsAreUsable(t *testing.T) {
	groups := nearGroups()
	if len(groups) < 300 {
		t.Fatalf("only %d groups", len(groups))
	}
	for _, g := range groups {
		all := slices.Concat(g.same, g.kinds)
		if len(all) < 2 || len(all) > 24 {
			t.Errorf("%d words in the group %v", len(all), g.same)
		}
		seen := map[string]bool{}
		for _, w := range all {
			if seen[w] {
				t.Errorf("%q twice in the group %v", w, g.same)
			}
			seen[w] = true
		}
		for _, w := range g.kinds {
			if utf8.RuneCountInString(w) < 2 {
				t.Errorf("%q is a single character on the right: it is never looked for inside a sentence", w)
			}
		}
	}
}

func nearTexts(t *testing.T, texts []string, q string, edit func(*searchOpts)) (matches, near []string) {
	t.Helper()
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{6}
	var rows []record
	for i, s := range texts {
		rows = append(rows, withMeta(makeRecord("chatgpt", zeroSHA, s, "user", s), time.Date(2026, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC), "", ""))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	o := searchOpts{Query: q, ForPage: true, Context: 100}
	if edit != nil {
		edit(&o)
	}
	res, err := searchVaultContext(dir, key, o)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Matches {
		matches = append(matches, m.Text)
	}
	for _, m := range res.Near {
		near = append(near, m.Text)
		if m.Snippet == nil || !slices.ContainsFunc(m.Snippet, func(s searchSpan) bool { return s.H }) {
			t.Errorf("the word it was found by is not marked: %+v", m.Snippet)
		}
	}
	return matches, near
}

func TestOtherWordsForTheSameThing(t *testing.T) {
	old, oldSenses := nearGroups, senses
	defer func() { nearGroups, senses = old, oldSenses }()
	senses = func() *wordSense { return nil } // the list alone, as when the vectors cannot be read
	nearGroups = func() []nearGroup {
		return []nearGroup{{[]string{"饮品", "喝的", "茶"}, []string{"咖啡", "可乐", "coffee"}}, {[]string{"牙医", "看牙"}, []string{"智齿"}}}
	}
	texts := []string{"早上改喝咖啡了", "冰箱里还有两瓶可乐", "茶叶送给了老师", "周五去拔智齿", "coffeehouse 的灯坏了", "买了新饮品，还没开"}

	// What holds the words comes first and alone counts as found; the others are apart.
	m, n := nearTexts(t, texts, "饮品", nil)
	if !slices.Equal(m, []string{"买了新饮品，还没开"}) || len(n) != 2 || !slices.Contains(n, "早上改喝咖啡了") || !slices.Contains(n, "冰箱里还有两瓶可乐") {
		t.Errorf("饮品: %v / %v", m, n)
	}
	// A kind leads to what it is a kind of, not to the other kinds.
	if _, n := nearTexts(t, texts, "咖啡", nil); !slices.Equal(n, []string{"买了新饮品，还没开"}) {
		t.Errorf("咖啡: %v", n)
	}
	// Nothing in those words, one thing in others.
	if m, n := nearTexts(t, texts, "我上次什么时候看牙来着？", nil); len(m) != 0 || !slices.Equal(n, []string{"周五去拔智齿"}) {
		t.Errorf("看牙: %v / %v", m, n)
	}
	// The dates and the source the person picked hold here too.
	if _, n := nearTexts(t, texts, "饮品", func(o *searchOpts) { o.From = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC) }); !slices.Equal(n, []string{"冰箱里还有两瓶可乐"}) {
		t.Errorf("from February: %v", n)
	}
	if _, n := nearTexts(t, texts, "饮品", func(o *searchOpts) { o.Source = "claude" }); len(n) != 0 {
		t.Errorf("another source: %v", n)
	}
	// Only the page asks for it: an AI brings its own words, and the terminal finds what is typed.
	if _, n := nearTexts(t, texts, "饮品", func(o *searchOpts) { o.ForPage = false }); len(n) != 0 {
		t.Errorf("not on the page: %v", n)
	}
	for _, s := range []string{"T().otherWords", "T().alsoOther"} {
		if !strings.Contains(studioScript, s) {
			t.Errorf("the page does not say that these are other words: %s", s)
		}
	}
}

// A replaced entry found this way shows what counts now before it.
func TestOtherWordsShowWhatCountsNow(t *testing.T) {
	old, oldSenses := nearGroups, senses
	defer func() { nearGroups, senses = old, oldSenses }()
	senses = func() *wordSense { return nil } // the list alone, as when the vectors cannot be read
	nearGroups = func() []nearGroup { return []nearGroup{{[]string{"假期", "国庆"}, nil}} }
	dir, key, was, now := holidayVault(t)
	res, err := searchVaultContext(dir, key, searchOpts{Query: "假期", ForPage: true})
	if err != nil || len(res.Matches) != 0 || len(res.Near) != 2 || res.Near[0].ID != now || res.Near[1].ID != was {
		t.Fatalf("%+v %v", res.Near, err)
	}
}
