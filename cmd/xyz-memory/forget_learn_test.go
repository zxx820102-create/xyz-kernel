package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 忘掉一条笔记：回执看得出它从没有「第几段对话」，大批导入不为它去试，也不误报没核对完。
func TestForgettingANoteCausesNoFalseAlarm(t *testing.T) {
	defer func(v int) { searchBudget = v }(searchBudget)
	searchBudget = 40 * tryCost
	f := &againFixture{kind: "chatgpt", dir: filepath.Join(t.TempDir(), "vault"), key: [32]byte{9}}
	note, _ := parsePastedNote([]byte("一条笔记"))
	if _, err := ingestRecords(f.dir, f.key, note, 100, true); err != nil {
		t.Fatal(err)
	}
	if _, err := forgetRecord(f.dir, f.key, note[0]["id"]); err != nil {
		t.Fatal(err)
	}
	rows, err := readForgetReceipts(f.dir, f.key)
	if err != nil || len(rows) != 1 {
		t.Fatalf("回执应是一行：%d %v", len(rows), err)
	}
	if at, err := time.Parse(time.RFC3339Nano, rows[0].Time); err != nil || time.Since(at) > time.Minute || time.Since(at) < 0 {
		t.Fatalf("旧版读不懂时间：%s %v", rows[0].Time, err)
	}
	if j := f.again(t, someChats(60)); j["added"] != 300 || j["unsure_forgotten"] != 0 {
		t.Fatalf("误报没核对完：%v", j)
	}
}

// 当年选错了来源、整段都忘掉的：别的对话当年用的是哪个来源，就照那个去对。
func TestForgottenUnderAWrongSourceLabelStaysForgotten(t *testing.T) {
	old := someChats(4)
	for _, meta := range []bool{true, false} {
		f := newAgain(t, "deepseek", meta, old)
		for i := range old[2].msgs {
			f.forgetOld(t, 2, i)
		}
		f.kind = "chatgpt"
		if j := f.again(t, moved(old)); j["blocked_forgotten"] != 5 {
			t.Fatalf("meta=%v：%v", meta, j)
		}
	}
}

// 旧版忘掉的一句，导出一来就靠旧编号认出，同时给回执补上内容标识：接着合进来的另一台
// 电脑的备份、放进来的旧卷，编号不同、也没有第几段可推，照样挡得住。
func TestOldReceiptLearnsTheMessagesOwnName(t *testing.T) {
	old := someChats(4)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := newAgain(t, kind, meta, old)
		for i := range old[1].msgs { // 整段，加另一段里的一句
			f.forgetOld(t, 1, i)
		}
		f.forgetOld(t, 2, 3)
		gone := []string{old[2].msgs[3].id}
		for _, m := range old[1].msgs {
			gone = append(gone, m.id)
		}
		f.again(t, old)
		if rows, err := readForgetReceipts(f.dir, f.key); err != nil || len(rows) != 12 {
			t.Fatalf("回执应是 6 对：%d 行 %v", len(rows), err)
		}
		if set, _ := loadForgotten(f.dir, f.key); set.plainUntil != "" {
			t.Fatal("补过的回执还要去试旧编号")
		}
		other, err := parseDirectInput("", "c.json", exportJSON(t, kind, old))
		if err != nil {
			t.Fatal(err)
		}
		if res, err := ingestRecords(f.dir, f.key, other, maxRecords, false); err != nil || res.Blocked != 6 || res.Added != 0 {
			t.Fatalf("合进另一台电脑的：%+v %v", res, err)
		}
		f.volume(t, "z-other", other)
		f.sameOnce(t, old, gone...)
	})
}

// 补记不成，不影响这次导入。
func TestImportGoesOnWhenTheReceiptCannotLearn(t *testing.T) {
	old := someChats(3)
	f := newAgain(t, "chatgpt", true, old)
	f.forgetOld(t, 1, 1)
	stuck := filepath.Join(f.dir, ".xyz-forget")
	if err := os.Mkdir(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stuck, "someone-elses"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if j := f.again(t, moved(old)); j["blocked_forgotten"] != 1 {
		t.Fatalf("%v", j)
	}
	f.sameOnce(t, append([]aChat{old[0]}, moved(old)...), old[1].msgs[1].id)
	if rows, err := readForgetReceipts(f.dir, f.key); err != nil || len(rows) != 1 {
		t.Fatalf("回执应原样：%d %v", len(rows), err)
	}
}
