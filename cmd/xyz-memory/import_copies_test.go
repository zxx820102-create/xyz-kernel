package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// 同一段对话被整份再存过一遍（两份 id 不同、来源哈希不同）时，按时间排序不能把两份
// 混在一起：每一份各自连贯（问、答、追问、答），看前后不会把一段对话切成两半。
// 两份连秒都一样的只显示一份（twins_test.go）；这里第二份的时间差一秒，所以是两份。
func TestOrderKeepsTwoCopiesOfOneConversationApart(t *testing.T) {
	const shaB = "1111111111111111111111111111111111111111111111111111111111111111"
	times := []string{"2026-06-15T03:00:00Z", "2026-06-15T03:00:20Z", "2026-06-15T03:01:00Z", "2026-06-15T03:01:20Z"}
	roles := []string{"user", "assistant", "user", "assistant"}
	texts := []string{"问1", "答1", "追问2", "答2"}
	build := func(sha, pos, sec string) []record {
		var rows []record
		for i := range times {
			r := makeRecord("chatgpt", sha, pos+texts[i], roles[i], texts[i])
			r["time"], r["conv"] = times[i][:18]+sec+"Z", "conv-same"
			rows = append(rows, r)
		}
		return rows
	}
	a, b := build(zeroSHA, "cg:0:", "0"), build(shaB, "cg:1:", "1")
	vol1, vol2 := filepath.Join("v", "a.vol"), filepath.Join("v", "b.vol")
	snap, err := buildVaultSnapshot([]string{vol1, vol2}, map[string]cachedVol{vol1: {rows: a}, vol2: {rows: b}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, id := range snap.order {
		got = append(got, snap.byID[id]["source_sha256"][:1]+snap.byID[id]["text"])
	}
	want := "0问1 0答1 0追问2 0答2 1问1 1答1 1追问2 1答2"
	if strings.Join(got, " ") != want {
		t.Fatalf("two copies of one conversation got mixed:\n got  %s\n want %s", strings.Join(got, " "), want)
	}
}
