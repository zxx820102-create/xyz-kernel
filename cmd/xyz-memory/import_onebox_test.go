package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// One-box import: source is auto-detected; the page no longer asks users to pick a source dropdown or sends one to the server.
func TestOneBoxPageHasNoSourcePicker(t *testing.T) {
	for _, bad := range []string{`id="src"`, "这段内容来自哪里", "$('src')", "srcLabel", "Where this text comes from", `value="deepseek"`} {
		if strings.Contains(studioHTML, bad) {
			t.Errorf("the page must not ask where the content comes from: found %q", bad)
		}
	}
	if strings.Contains(studioScript, "source: $(") {
		t.Error("the page must not send a source")
	}
	for _, want := range []string{"by_hand: !!byHand", "认出是", "Recognised"} {
		if !strings.Contains(studioScript, want) {
			t.Errorf("Studio script lacks %q", want)
		}
	}
	// 看（按来源筛选）保留。
	if !strings.Contains(studioScript, "by_source") {
		t.Error("the search page keeps its source filter buttons")
	}
}

func oneBoxImport(t *testing.T, tok string, req map[string]any) (int, map[string]any, [32]byte, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{9}
	h := newStudioHandler(dir, key, tok)
	ck := studioLogin(t, h, tok)
	body, _ := json.Marshal(req)
	code, _, raw := studioImport(t, h, ck, string(body))
	var j map[string]any
	_ = json.Unmarshal([]byte(raw), &j)
	return code, j, key, raw
}

// 不带来源：ChatGPT 的 zip 被认出来，记录与旧写法（--source chatgpt）逐字相同，时间、标题、会话 id 都在。
func TestOneBoxAutoDetectsChatGPTZip(t *testing.T) {
	code, j, _, raw := oneBoxImport(t, "tok-onebox-1234567", map[string]any{"filename": "export.zip", "content_b64": base64.StdEncoding.EncodeToString(chatgptZip(t))})
	if code != 200 || j["added"] != float64(3) || j["kind"] != "chatgpt" || j["found"] != float64(3) {
		t.Fatalf("auto-detect zip: %d %s", code, raw)
	}
	auto, err := parseDirectInput("", "export.zip", chatgptZip(t))
	if err != nil {
		t.Fatal(err)
	}
	old, err := parseDirectInput("chatgpt", "export.zip", chatgptZip(t))
	if err != nil || len(auto) != len(old) {
		t.Fatalf("auto vs explicit: %v %d %d", err, len(auto), len(old))
	}
	for i := range auto {
		if auto[i]["id"] != old[i]["id"] || auto[i]["source"] != "chatgpt" || auto[i]["time"] != old[i]["time"] || auto[i]["title"] != old[i]["title"] || auto[i]["conv"] != old[i]["conv"] {
			t.Fatalf("row %d changed by auto-detect: %v vs %v", i, auto[i], old[i])
		}
	}
	if a := byText(auto, "搬家公司"); a["time"] != "2026-06-15T08:30:00Z" || a["title"] != "搬家清单" {
		t.Fatalf("time/title lost: %v", a)
	}
}

func TestOneBoxAutoDetectsClaudeAndNotes(t *testing.T) {
	cl := `[{"uuid":"c-1","name":"周末计划","chat_messages":[{"sender":"human","text":"周末去哪","created_at":"2026-05-02T10:00:00Z"},{"sender":"assistant","text":"去海边","created_at":"2026-05-02T10:01:00Z"}]}]`
	code, j, _, raw := oneBoxImport(t, "tok-onebox-claude1", map[string]any{"filename": "conversations.json", "content": cl})
	if code != 200 || j["kind"] != "claude" || j["found"] != float64(2) {
		t.Fatalf("claude: %d %s", code, raw)
	}
	rows, _ := parseDirectInput("", "conversations.json", []byte(cl))
	if rows[0]["conv"] != "c-1" || rows[0]["title"] != "周末计划" || rows[0]["time"] != "2026-05-02T10:00:00Z" {
		t.Fatalf("claude meta lost: %v", rows[0])
	}
	code, j, _, raw = oneBoxImport(t, "tok-onebox-notes12", map[string]any{"filename": "ideas.md", "content": "今天想到一个主意"})
	if code != 200 || j["kind"] != "text" || j["found"] != float64(1) || j["added"] != float64(1) {
		t.Fatalf("plain md must become one note: %d %s", code, raw)
	}
}

// 直接粘贴的文字一律是笔记，哪怕长得像导出文件。
func TestOneBoxPastedTextIsAlwaysANote(t *testing.T) {
	looksLikeExport := `[{"title":"x","mapping":{"a":{"message":{"author":{"role":"user"},"content":{"parts":["你好"]}}}}}]`
	code, j, _, raw := oneBoxImport(t, "tok-onebox-paste12", map[string]any{"filename": "note.md", "content": looksLikeExport, "by_hand": true})
	if code != 200 || j["kind"] != "text" || j["found"] != float64(1) {
		t.Fatalf("pasted export-looking text: %d %s", code, raw)
	}
	// 同一段话，按老办法（不标粘贴）仍会被当导出认——旧调用方不变。
	if rows, err := parseDirectInput("", "note.md", []byte(looksLikeExport)); err != nil || rows[0]["source"] != "chatgpt" {
		t.Fatalf("old path changed: %v %v", err, rows)
	}
	// 粘贴的 id 与旧版存的同一段笔记一致：重复粘贴会被跳过。
	old, _ := parseDirectInput("text", "note.md", []byte("今天想到一个主意"))
	p, err := parsePastedNote([]byte("今天想到一个主意"))
	if err != nil || p[0]["id"] != old[0]["id"] {
		t.Fatalf("pasted note id changed: %v", err)
	}
}

// 命令行：--source 可不填；不填时 zip 里的 ChatGPT 导出自动认出，旧写法仍可用。
func TestOneBoxImportFolderSourceOptional(t *testing.T) {
	kp, dir, _, err := prepareStartPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "export.zip"), chatgptZip(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.md"), []byte("一条笔记"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"import-folder", "--key", kp, "--dir", dir, "--from", src}, bytes.NewReader(nil), &out, false, false); err != nil {
		t.Fatalf("no --source: %v", err)
	}
	if s := out.String(); !strings.Contains(s, "added=4") || !strings.Contains(s, "chatgpt:3") || !strings.Contains(s, "text:1") {
		t.Fatalf("summary must say what was recognised: %q", s)
	}
	if strings.Contains(tooBigMessage(dir), "--source") {
		t.Error("the copy-paste command no longer needs --source")
	}
	if !strings.Contains(usageText, "[--source TAG]") {
		t.Error("help must show --source as optional")
	}
}
