package main

import (
	"path/filepath"
	"testing"
)

// E37：旧版选过非默认来源（或旧提示带了与内容不符的 --source）存下的同一文件、同一段话，
// 新版自动认来源后再导，不得多出一条，也不得并掉同一文件里本来就重复的两句。
func TestReimportAfterOldSourceChoiceAddsNothing(t *testing.T) {
	twice := `[{"uuid":"c-2","name":"闲聊","chat_messages":[{"sender":"human","text":"好的","created_at":"2026-05-02T10:00:00Z"},{"sender":"human","text":"好的","created_at":"2026-05-02T10:01:00Z"}]}]`
	cases := []struct {
		name, oldSource, filename, body string
		byHand                          bool
	}{
		{"旧版下拉选 DeepSeek 存的 .md", "deepseek", "ideas.md", "今天想到一个关于花园的主意。", false},
		{"旧版下拉选 Claude 存的粘贴", "claude", "note.md", "从 Claude 抄来的一段话。", true},
		{"旧命令 --source chatgpt 存的 Claude 导出", "chatgpt", "conversations.json", `[{"uuid":"c-1","name":"周末计划","chat_messages":[{"sender":"human","text":"周末去哪","created_at":"2026-05-02T10:00:00Z"}]}]`, false},
		{"同一文件里两句一模一样的话各算一条", "chatgpt", "conversations.json", twice, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "vault")
			key := [32]byte{7}
			old, err := parseDirectInput(c.oldSource, c.filename, []byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ingestRecords(dir, key, old, maxRecords, c.byHand); err != nil {
				t.Fatal(err)
			}
			now, err := parseImportRows(c.byHand, "", c.filename, []byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			res, err := ingestRecords(dir, key, now, maxRecords, c.byHand)
			if err != nil {
				t.Fatal(err)
			}
			if res.Added != 0 {
				t.Errorf("同一内容再导多出 %d 条（旧来源 %s）", res.Added, c.oldSource)
			}
			st, err := vaultStatsDir(dir, key)
			if err != nil {
				t.Fatal(err)
			}
			if st.Total != len(old) {
				t.Errorf("库里 %d 条，应仍是 %d 条", st.Total, len(old))
			}
		})
	}
}

// 同一来源下位置不同的同一句话是两条，不能因为「同内容」被并掉。
func TestSameSourceSameTextDifferentPositionStaysTwo(t *testing.T) {
	body := `[{"uuid":"c-2","name":"闲聊","chat_messages":[{"sender":"human","text":"好的","created_at":"2026-05-02T10:00:00Z"},{"sender":"human","text":"好的","created_at":"2026-05-02T10:01:00Z"}]}]`
	rows, err := parseImportRows(false, "", "conversations.json", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := ingestRecords(filepath.Join(t.TempDir(), "vault"), [32]byte{7}, rows, maxRecords, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 2 {
		t.Errorf("Added=%d，应为 2", res.Added)
	}
}
