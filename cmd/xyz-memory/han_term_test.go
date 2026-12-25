package main

import (
	"path/filepath"
	"testing"
)

// A one-character word next to other words (猫 口味) must find 猫换粮了.
func TestSingleHanWordFindsLongerText(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	want := makeRecord("text", zeroSHA, "a", "note", "猫换粮了，现在吃鸡肉冻干")
	rows := []record{
		want,
		makeRecord("text", zeroSHA, "b", "note", "口味偏淡，少放盐"),
		makeRecord("text", zeroSHA, "c", "note", "周末去爬山"),
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	found := func(query string) []string {
		res, err := searchVaultDir(dir, key, query, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		return idsOf(res)
	}
	if got := found("猫 粮食"); len(got) != 1 || got[0] != want["text"] {
		t.Fatalf("猫 粮食 found %v, want only the cat entry", got)
	}
	if got := found("猫 口味"); len(got) != 2 {
		t.Fatalf("猫 口味 found %d entries, want the cat and the taste one", len(got))
	}
	// Inside a longer phrase nothing changes: single characters are not split out.
	if got := found("猫头鹰"); len(got) != 0 {
		t.Fatalf("猫头鹰 found %v, want nothing", got)
	}
}

// The 月 and 日 of a date are not words of their own: they must not pull in every
// entry that has a moon or a day in it.
func TestDateInQueryDoesNotSearchForMoonAndDay(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	rows := []record{
		makeRecord("text", zeroSHA, "a", "note", "4月8日去看牙医"),
		makeRecord("text", zeroSHA, "b", "note", "今晚月亮很圆"),
		makeRecord("text", zeroSHA, "c", "note", "他是日本人"),
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	res, err := searchVaultDir(dir, key, "4月8日 牙医", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if got := idsOf(res); len(got) != 1 || got[0] != rows[0]["text"] {
		t.Fatalf("found %v, want only the dentist", got)
	}
}

// A new person's vault holds one entry and takes a scoring path of its own.
func TestSingleHanWordInAVaultOfOneEntry(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{makeRecord("text", zeroSHA, "a", "note", "猫换粮了")}, 100); err != nil {
		t.Fatal(err)
	}
	if res, err := searchVaultDir(dir, key, "猫 口味", "", 10); err != nil || len(res.Matches) != 1 {
		t.Fatalf("matches %d, err %v; want the one entry", len(res.Matches), err)
	}
}

// Among single characters the rarer one counts more.
func TestRareSingleHanWordRanksFirst(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	rows := []record{makeRecord("text", zeroSHA, "cat", "note", "猫换粮了呀")}
	for i, s := range []string{"我去爬山啦", "我去游泳啦", "我去上班啦", "我去买菜啦"} {
		rows = append(rows, makeRecord("text", zeroSHA, string(rune('a'+i)), "note", s))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	res, err := searchVaultDir(dir, key, "我 猫", "", 10)
	if err != nil || len(res.Matches) != 5 || res.Matches[0].Text != rows[0]["text"] {
		t.Fatalf("got %v, err %v; want all five with the cat first", idsOf(res), err)
	}
}

// "什么" asks; it must not put every sentence that holds it in front of the answer.
func TestAskingWordsDoNotSearch(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
	rows := []record{makeRecord("text", zeroSHA, "a", "note", "体检说花生过敏，以后别碰")}
	for i, s := range []string{"搬家先收什么？", "晚饭吃什么好呢", "你说什么都对", "什么时候交房租"} {
		rows = append(rows, makeRecord("text", zeroSHA, string(rune('b'+i)), "note", s))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	for q, n := range map[string]int{"我对什么过敏来着": 1, "什么": 4} { // nothing else to go by: they search after all
		res, err := searchVaultDir(dir, key, q, "", 10)
		if err != nil || len(res.Matches) != n || (n == 1 && res.Matches[0].Text != rows[0]["text"]) {
			t.Errorf("%s: %v %v", q, idsOf(res), err)
		}
	}
}
