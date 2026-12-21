package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type zipFile struct {
	name string
	data []byte
}

func makeZip(t testing.TB, files ...zipFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		fw, err := w.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ChatGPT 官方导出是 zip：对话在 conversations.json，旁边还有网页版、用户信息、图片。
func chatgptZip(t testing.TB) []byte {
	return makeZip(t,
		zipFile{"chat.html", []byte("<html>很大的网页版</html>")},
		zipFile{"user.json", []byte(`{"id":"user-x","email":"a@example.com"}`)},
		zipFile{"file-abc.png", []byte("\x89PNG\r\n\x1a\n\x00\x00binary")},
		zipFile{"conversations.json", chatgptFixture(t)},
	)
}

func TestParseDirectInputAcceptsChatGPTZip(t *testing.T) {
	rows, err := parseDirectInput("text", "chatgpt-export.zip", chatgptZip(t))
	if err != nil || len(rows) != 3 {
		t.Fatalf("zip import: rows=%d err=%v (a zip must not be called audio or an image)", len(rows), err)
	}
	if a := byText(rows, "搬家公司"); a["time"] != "2026-06-15T08:30:00Z" || a["title"] != "搬家清单" {
		t.Fatalf("zip rows lost time/title: %v", a)
	}
}

// 先导 conversations.json、再导同一份 zip：同一批记录，什么都不新增、也不冲突。
func TestZipAfterJSONAddsNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{3}
	j, err := parseDirectInput("text", "conversations.json", chatgptFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, j, maxRecords); err != nil {
		t.Fatal(err)
	}
	z, err := parseDirectInput("text", "export.zip", chatgptZip(t))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	st, err := ingestRecords(dir, key, z, maxRecords, false)
	if err != nil || st.Added != 0 || st.Skipped != 3 || st.Enriched != 0 {
		t.Fatalf("json then zip: %+v %v", st, err)
	}
}

func TestZipVariants(t *testing.T) {
	multi := makeZip(t,
		zipFile{"export/conversations-000.json", chatgptFixture(t)},
		zipFile{"export/conversations-001.json", []byte(`[{"title":"第二卷","id":"c-2","mapping":{"a":{"message":{"author":{"role":"user"},"create_time":1750000000,"content":{"parts":["第二个文件里的话"]}}}}}]`)},
	)
	if rows, err := parseDirectInput("text", "export.zip", multi); err != nil || len(rows) != 4 {
		t.Fatalf("split export: rows=%d err=%v", len(rows), err)
	}
	_, err := parseDirectInput("text", "photos.zip", makeZip(t, zipFile{"a.txt", []byte("hello")}))
	if err == nil || errors.Is(err, errNotText) || !strings.Contains(err.Error(), "conversations.json") {
		t.Fatalf("a zip without conversations.json must say so, got %v", err)
	}
}

// 防炸弹：解压后太大、条目太多都拒收，错误里写上限。
func TestZipBombLimits(t *testing.T) {
	big := bytes.Repeat([]byte(" "), 129<<20)
	copy(big, "[]")
	_, err := parseDirectInput("text", "bomb.zip", makeZip(t, zipFile{"conversations.json", big}))
	if err == nil || !strings.Contains(err.Error(), "128") {
		t.Fatalf("oversized conversations.json: want an error naming the 128 MB limit, got %v", err)
	}
	var many []zipFile
	for i := 0; i < 100001; i++ {
		many = append(many, zipFile{fmt.Sprintf("f/%d", i), nil})
	}
	_, err = parseDirectInput("text", "many.zip", makeZip(t, many...))
	if err == nil || !strings.Contains(err.Error(), "100000") {
		t.Fatalf("too many entries: want an error naming the limit, got %v", err)
	}
}

func TestStudioImportZipAsBase64(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{4}
	h := newStudioHandler(dir, key, "tok-zip-1234567890")
	ck := studioLogin(t, h, "tok-zip-1234567890")
	body, _ := json.Marshal(map[string]string{"source": "chatgpt", "filename": "export.zip", "content_b64": base64.StdEncoding.EncodeToString(chatgptZip(t))})
	code, j, raw := studioImport(t, h, ck, string(body))
	if code != 200 || j["added"] != 3 {
		t.Fatalf("zip via Studio: %d %s", code, raw)
	}
	bad, _ := json.Marshal(map[string]string{"filename": "x.zip", "content_b64": "!!not base64!!"})
	if code, _, raw := studioImport(t, h, ck, string(bad)); code != 400 || !strings.Contains(raw, "base64") {
		t.Fatalf("bad base64: %d %s", code, raw)
	}
}

// 超过上限：413，写明上限和怎么办，不再只说 bad request。
func TestStudioImportTooBigSaysLimit(t *testing.T) {
	h := newStudioHandler(filepath.Join(t.TempDir(), "vault"), [32]byte{4}, "tok-big-1234567890")
	ck := studioLogin(t, h, "tok-big-1234567890")
	body := `{"source":"text","filename":"big.json","content":"` + strings.Repeat("a", 65<<20) + `"}`
	code, _, raw := studioImport(t, h, ck, body)
	if code != 413 || !strings.Contains(raw, "64 MB") || !strings.Contains(raw, "import-folder") {
		t.Fatalf("too big: %d %q", code, raw)
	}
}

func TestImportFolderTakesZipAndNamesTooBigFiles(t *testing.T) {
	kp, dir, _, err := prepareStartPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "export.zip"), chatgptZip(t), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = run([]string{"import-folder", "--key", kp, "--dir", dir, "--from", src, "--source", "chatgpt"}, bytes.NewReader(nil), &out, false, false)
	if err != nil || !strings.Contains(out.String(), "added=3") || strings.Contains(out.String(), "unsupported=1") {
		t.Fatalf("import-folder zip: %v %q", err, out.String())
	}
	f, err := os.Create(filepath.Join(src, "huge.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(129 << 20); err != nil {
		t.Fatal(err)
	}
	f.Close()
	out.Reset()
	_ = run([]string{"import-folder", "--key", kp, "--dir", dir, "--from", src, "--source", "chatgpt"}, bytes.NewReader(nil), &out, false, false)
	if !strings.Contains(out.String(), "huge.json") || !strings.Contains(out.String(), "128") {
		t.Fatalf("a skipped oversized file must be named with the limit: %q", out.String())
	}
}

func TestStudioUIReadsZipAsBinary(t *testing.T) {
	js := studioScript
	for _, want := range []string{"content_b64", "arrayBuffer", "MAX_IMPORT_MB = 64"} {
		if !strings.Contains(js, want) {
			t.Errorf("Studio script lacks %q", want)
		}
	}
	if maxStudioImport != 64<<20 {
		t.Errorf("maxStudioImport = %d, script says 64 MB", maxStudioImport)
	}
}
