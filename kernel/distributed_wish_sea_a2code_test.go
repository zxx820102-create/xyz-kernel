package kernel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A2CODE 第 1 件（内核层）：同句再投不覆盖已实现；旧日志里已有的"退回未实现"行回放时不再抹掉已实现。

func TestA2CodeRepostKeepsFulfilledAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	sea, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	w, err := sea.PostWishDurable("visitor", "healing/wish", "希望妈妈手术顺利", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sea.ConfirmFulfilledDurable(w.ID, "visitor", "helper-a"); err != nil {
		t.Fatal(err)
	}
	w2, err := sea.PostWishDurable("visitor", "healing/wish", "希望妈妈手术顺利", true)
	if err != nil {
		t.Fatal(err)
	}
	if w2.ID != w.ID || !w2.Fulfilled || w2.HelperID != "helper-a" {
		t.Errorf("同句再投返回值应保留已实现：%+v", w2)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "public_wishes.jsonl"))
	lines := strings.Count(string(raw), "\n")
	t.Logf("A2CODE 日志行数=%d（修前 3：发愿、确认、再投）", lines)
	if lines != 2 {
		t.Errorf("同句再投不该再追加日志行，实得 %d 行", lines)
	}
	_ = sea.Close()
	sea2, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	defer sea2.Close()
	got, err := sea2.ConfirmFulfilledDurable(w.ID, "visitor", "helper-b")
	if err != nil {
		t.Fatal(err)
	}
	if got.HelperID != "helper-a" {
		t.Errorf("重启后 helper=%s，应保持 helper-a", got.HelperID)
	}
}

func TestA2CodeReplayFulfilledIsSticky(t *testing.T) {
	// 旧版本已经在日志里留下了"已实现之后又来一行未实现"的记录：回放时已实现不许被抹掉。
	dir := t.TempDir()
	var key [32]byte
	sea, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := sea.PostWishDurable("visitor", "healing/wish", "旧日志里的愿", true)
	if _, err := sea.ConfirmFulfilledDurable(w.ID, "visitor", "helper-a"); err != nil {
		t.Fatal(err)
	}
	_ = sea.Close()
	pub := filepath.Join(dir, "public_wishes.jsonl")
	raw, _ := os.ReadFile(pub)
	first := strings.SplitN(string(raw), "\n", 2)[0] // 未实现的那行
	f, _ := os.OpenFile(pub, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(first + "\n")
	_ = f.Close()

	sea2, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	defer sea2.Close()
	pw := sea2.PublicWishes()
	if len(pw) != 1 || !pw[0].Fulfilled || pw[0].HelperID != "helper-a" {
		t.Errorf("回放后已实现应保留：%+v", pw)
	}
}

func TestA2CodePublicWishesOrderAndDedupe(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	sea, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"甲", "乙", "甲", "丙", "乙"} {
		if _, err := sea.PostWishDurable("v", "t", s, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sea.PostWishDurable("v", "t", "私密丁", false); err != nil {
		t.Fatal(err)
	}
	check := func(d *DistributedWishSea) {
		t.Helper()
		pw := d.PublicWishes()
		if len(pw) != 3 || pw[0].Description != "甲" || pw[1].Description != "乙" || pw[2].Description != "丙" {
			t.Errorf("公开愿应按首次出现顺序去重为 甲乙丙：%+v", pw)
		}
	}
	check(sea)
	_ = sea.Close()
	sea2, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	defer sea2.Close()
	check(sea2)
}
