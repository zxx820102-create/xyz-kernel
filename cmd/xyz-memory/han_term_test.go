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
