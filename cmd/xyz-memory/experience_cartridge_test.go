package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func TestBuildExperienceCartridgeTSVScrubsPrivacyAndKeepsVerdictsBlank(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	fakePath := "/" + "Users" + "/alice/secret"
	sample := "今天在 " + fakePath + " 踩了坑，联系 alice@example.com 或 13812345678，但\t改用隔离分支后立刻通过。"
	rows, err := parseDirectInput("text", "lesson.md", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil || len(byID) != 1 {
		t.Fatalf("expected 1 record, got %d (%v)", len(byID), err)
	}
	var id string
	for k := range byID {
		id = k
	}

	tsv, err := buildExperienceCartridgeTSV(dir, key, []string{id})
	if err != nil {
		t.Fatalf("buildExperienceCartridgeTSV failed: %v", err)
	}
	if strings.Contains(tsv, "alice@example.com") || strings.Contains(tsv, "13812345678") || strings.Contains(tsv, fakePath) {
		t.Fatalf("privacy leak in exported cartridge TSV:\n%s", tsv)
	}
	lines := strings.Split(strings.TrimSuffix(tsv, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected header + 1 row, got %d lines", len(lines))
	}
	cols := strings.Split(lines[1], "\t")
	if len(cols) != 16 {
		t.Fatalf("expected 16 TSV columns, got %d: %q", len(cols), cols)
	}
	// Columns 11..14 (机械核, 非作者判, 判词理由, 收否) MUST be blank for non-author gate.
	for _, idx := range []int{11, 12, 13, 14} {
		if cols[idx] != "" {
			t.Fatalf("verdict column %d must be blank, got %q", idx, cols[idx])
		}
	}
}

func TestStudioExperienceCardEndpoint(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	rows, err := parseDirectInput("text", "note.md", []byte("用现场验签代替口头承诺，别人立刻放心。"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	byID, _, _, _ := loadAllVolumeRecords(dir, key)
	var id string
	for k := range byID {
		id = k
	}

	tok := "exp-card-tok"
	h := newStudioHandler(dir, key, tok)
	payload, _ := json.Marshal(map[string]any{"ids": []string{id}})
	req := httptest.NewRequest(http.MethodPost, "/api/experience-card", bytes.NewReader(payload))
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "EXP-01") || !strings.Contains(rec.Body.String(), "可复用经验") {
		t.Fatalf("unexpected experience-card response: %s", rec.Body.String())
	}
}

// exportOneNote stores one fictional note with the product's own import path and
// returns the exported TSV for it.
func exportOneNote(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	rows, err := parseDirectInput("text", "n.md", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil || len(byID) != 1 {
		t.Fatalf("expected 1 record, got %d (%v)", len(byID), err)
	}
	var id string
	for k := range byID {
		id = k
	}
	tsv, err := buildExperienceCartridgeTSV(dir, key, []string{id})
	if err != nil {
		t.Fatal(err)
	}
	return tsv
}

// Each case violates exactly one masking rule; the fixtures are made up.
func TestExperienceCartridgeMasksEachKind(t *testing.T) {
	hex64 := strings.Repeat("9f86d081", 8)
	cases := []struct{ name, text, secret string }{
		{"key-split shard", "分片 2-" + hex64 + " 放保险柜", hex64},
		{"long hex key", "钥匙 " + hex64 + " 别外传", hex64},
		{"32-char hex", "校验 " + hex64[:32] + " 记下", hex64[:32]},
		{"password=", "登录 password=Hunter2Secret! 之后", "Hunter2Secret"},
		{"口令是", "口令是 Zebra-Maple-77 记一下", "Zebra-Maple-77"},
		{"pem block", "备份 -----" + "BEGIN OPENSSH PRIVATE " + "KEY----- b3BlbnNzaC1rZXktdjEAAAAABG5vbmU= -----" + "END OPENSSH PRIVATE " + "KEY----- 完", "b3BlbnNzaC1rZXktdjEAAAAABG5vbmU"},
		{"bearer", "头部 Authorization: Bearer abcDEF123456.xyz789 结束", "abcDEF123456"},
		{"jwt", "令牌 ey" + "JhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk 结束", "dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
		{"slack", "机器人 xo" + "xb-1234567890-abcdefghijkl 用过", "1234567890-abcdefghijkl"},
		{"url token", "打开 https://example.test/x?token=QwErTy12345&a=1 看看", "QwErTy12345"},
		{"ghp underscore tail", "仓库 gh" + "p_abcdefghijklmnopqrstuvwxyz0123_tail 用过", "abcdefghijklmnopqrstuvwxyz0123"},
		{"tilde path", "日记在 ~/Documents/diary-2026.txt 里", "diary-2026"},
		{"root path", "配置在 /root/.config/secret-app/conf 里", "secret-app"},
		{"mnt path", "挂载 /mnt/backup/private/notes 里", "backup/private"},
		{"windows path", "文件 D:\\私人\\病历\\报告.pdf 在盘里", "病历"},
		{"id card", "身份证 11010519491231002X 登记", "11010519491231002X"},
		{"bank card", "卡号 6222020200112233445 绑定", "6222020200112233445"},
		{"bank card spaced", "卡号 6222 0202 0011 2233 绑定", "0011 2233"},
		{"phone spaced", "电话 138 1234 5678 请回", "1234 5678"},
		{"landline", "座机 010-12345678 请回", "12345678"},
		{"file url", "附件 file:///private/var/folders/abc/secret.txt 在盘里", "folders/abc"},
		{"unc share", "共享 \\\\fileserver\\私人\\病历 放着", "病历"},
		{"password then space", "数据库密码 Hunter2Secret! 别忘了", "Hunter2Secret"},
		{"base64 key without prefix", "云钥匙 wJalrXUtnFEMIK7MDENGbPxRfiCYEXAMPLEKEYab 别外传", "wJalrXUtnFEMIK7MDENGbPxRfiCYEXAMPLEKEY"},
		{"single-level tilde path", "清单在 ~/notes2026.txt 里", "notes2026"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tsv := exportOneNote(t, c.text)
			if strings.Contains(tsv, c.secret) {
				t.Fatalf("%q leaked into the exported cartridge:\n%s", c.secret, tsv)
			}
			if !strings.Contains(tsv, "redacted") {
				t.Fatalf("expected a [redacted-...] marker:\n%s", tsv)
			}
		})
	}
}

// The 原句 column is not exported, and the summary column is capped.
func TestExperienceCartridgeDoesNotExportQuoteAndCapsSummary(t *testing.T) {
	tail := "尾巴标记ZZZ"
	text := "他说 \"先备份\"\t再改。" + strings.Repeat("很长的一句话。", 40) + tail
	tsv := exportOneNote(t, text)
	lines := strings.Split(strings.TrimSuffix(tsv, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("want header + 1 row, got %d lines", len(lines))
	}
	cols := strings.Split(lines[1], "\t")
	if len(cols) != 16 {
		t.Fatalf("want 16 columns, got %d", len(cols))
	}
	if cols[15] != "" {
		t.Fatalf("原句 column must stay empty, got %q", cols[15])
	}
	// Not chain.Load: it needs an accepted root row, which only a reviewer can add.
	if lines[0]+"\n" != chain.Header+"\n" {
		t.Fatalf("header differs from the repo's cartridge header: %q", lines[0])
	}
	if n := utf8.RuneCountInString(cols[5]); n > 49 {
		t.Fatalf("summary column too long: %d runes", n)
	}
	if strings.Contains(tsv, tail) {
		t.Fatal("text beyond the summary cap was exported")
	}
}

// The grade column and the page must not claim more than the masking does.
func TestExperienceCartridgeDoesNotClaimScrubbed(t *testing.T) {
	tsv := exportOneNote(t, "用现场验签代替口头承诺。")
	if strings.Contains(tsv, "脱敏") {
		t.Fatalf("exported cartridge claims 脱敏:\n%s", tsv)
	}
	src, err := os.ReadFile("experience_cartridge.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "privacy-scrubbed") || strings.Contains(string(src), "ready to share") {
		t.Fatal("experience_cartridge.go comments still over-claim")
	}
}

// Studio has a button for it, in both languages, and the notice says what is not masked.
func TestStudioHasExperienceCardButton(t *testing.T) {
	for _, want := range []string{"experienceBtn", "/api/experience-card", "人名", "names"} {
		if !strings.Contains(studioScript, want) {
			t.Errorf("Studio page lacks %q", want)
		}
	}
	if strings.Count(studioScript, "\n    experience:") != 2 {
		t.Error("i18n key experience must exist in both zh and en")
	}
}
