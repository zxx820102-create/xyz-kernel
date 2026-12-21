package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// fakeWAV builds a fictional 440 Hz mono 8 kHz 16-bit tone: 44 header bytes
// plus 8000 samples, 16,044 bytes like the GAP reproduction file.
func fakeWAV() []byte {
	var b bytes.Buffer
	data := 16000
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+data))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(data))
	for i := 0; i < data/2; i++ {
		_ = binary.Write(&b, binary.LittleEndian, int16(12000*math.Sin(2*math.Pi*440*float64(i)/8000)))
	}
	return b.Bytes()
}

// browserText mimics File.text(): every invalid byte becomes U+FFFD.
func browserText(raw []byte) string {
	var b strings.Builder
	for len(raw) > 0 {
		r, n := utf8.DecodeRune(raw)
		b.WriteRune(r)
		raw = raw[n:]
	}
	return b.String()
}

func nonTextSamples() map[string][]byte {
	wav := fakeWAV()
	repl := string(utf8.RuneError)
	return map[string][]byte{
		"wav":          wav,
		"wav-as-text":  []byte(browserText(wav)),
		"png":          append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0x10, 0xff}, 64)...),
		"jpeg-as-text": []byte(browserText(append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{0xc3, 0x28, 0xa0}, 50)...))),
		"mp4":          append([]byte("\x00\x00\x00\x20ftypisom"), bytes.Repeat([]byte("x"), 64)...),
		"mp3-id3":      append([]byte("ID3\x04\x00\x00"), bytes.Repeat([]byte("y"), 64)...),
		"ogg":          append([]byte("OggS\x00\x02"), bytes.Repeat([]byte("z"), 64)...),
		"silk-wechat":  []byte("\x02#!SILK_V3" + strings.Repeat(repl, 40)),
		"invalid-utf8": {0x61, 0xc3, 0x28, 0x62},
		"mostly-fffd":  []byte("abc" + strings.Repeat(repl, 30)),
	}
}

func TestParseDirectInputRejectsNonText(t *testing.T) {
	for name, raw := range nonTextSamples() {
		rows, err := parseDirectInput("text", name+".bin", raw)
		if !errors.Is(err, errNotText) || rows != nil {
			t.Errorf("%s: want errNotText, got %d rows, %v", name, len(rows), err)
		}
	}
	if !strings.Contains(errNotText.Error(), "现在还存不了原声，先没有存") {
		t.Fatalf("message must be plain words: %q", errNotText)
	}
}

func TestParseDirectInputKeepsRealText(t *testing.T) {
	repl := string(utf8.RuneError)
	for _, text := range []string{
		"虚构样例：外婆说冬至要吃饺子，" + repl + repl + "那天下了雪。",
		"ID3 标签是 MP3 文件里存歌名的地方。",
		"RIFF 是一种容器格式，WAV 用的就是它。",
		"OggS is the page marker of an Ogg stream.",
		"ID3标签是 MP3 里存歌名的地方。",
		"OggS页头",
		"fLaC格式",
		"MP4 ftyp 盒子",
		"ID3\n这是我关于 ID3 标签的笔记。",
		"OggS\n记录 Ogg 页头结构。",
	} {
		if rows, err := parseDirectInput("text", "note.md", []byte(text)); err != nil || len(rows) != 1 {
			t.Errorf("%q: want one row, got %d, %v", text, len(rows), err)
		}
	}
}

// GAP reproduction: a 16 KB wav dragged into Studio used to return 200 and be
// stored as one garbled note. Now it is refused and the vault count is unchanged.
func TestStudioImportRefusesAudio(t *testing.T) {
	f := newForgetFixture(t)
	h := newStudioHandler(f.dir, f.key, "test-token")
	before, err := vaultStatsDir(f.dir, f.key)
	if err != nil || before.Total != 3 {
		t.Fatalf("fixture: %+v %v", before, err)
	}
	files := forgetFiles(t, f.dir)
	body, _ := json.Marshal(map[string]string{"source": "voice", "filename": "small-voice.wav", "content": browserText(fakeWAV())})
	r := studioTestRequest(http.MethodPost, "/api/import", bytes.NewReader(body))
	r.Header.Set("X-XYZ-Memory-Token", "test-token")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), "还存不了原声") {
		t.Fatalf("want 415 with plain words, got %d %q", w.Code, w.Body.String())
	}
	after, err := vaultStatsDir(f.dir, f.key)
	if err != nil || after.Total != before.Total || len(forgetFiles(t, f.dir)) != len(files) {
		t.Fatalf("vault changed: %+v -> %+v %v", before, after, err)
	}
	if res, _ := searchVaultDir(f.dir, f.key, "RIFF", "", 50); len(res.Matches) != 0 {
		t.Fatalf("garbled audio is searchable: %+v", res.Matches)
	}
}

func TestImportFolderReportsUnsupported(t *testing.T) {
	f := newForgetFixture(t)
	src := t.TempDir()
	for name, raw := range map[string][]byte{
		"note.txt":    []byte("虚构样例：今天去公园散步。"),
		"a.wav":       fakeWAV(),
		"b.wav":       fakeWAV(),
		"fake.txt":    fakeWAV(),
		".DS_Store":   {0, 0, 0, 1},
		"sub/ignored": []byte("x"),
	} {
		p := filepath.Join(src, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := importFolderToDir(vaultRef{dir: f.dir}, src, "text", f.key, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "files=1 added=1") || !strings.Contains(got, "unsupported=3") || !strings.Contains(got, "跳过了 3 个不支持的文件") {
		t.Fatalf("unexpected report: %q", got)
	}
	only := t.TempDir()
	_ = os.WriteFile(filepath.Join(only, "voice.wav"), fakeWAV(), 0o600)
	out.Reset()
	if err := importFolderToDir(vaultRef{dir: f.dir}, only, "text", f.key, &out); !errors.Is(err, errFormat) || !strings.Contains(out.String()+err.Error(), "跳过了 1 个不支持的文件") {
		t.Fatalf("all-unsupported folder: %q %v", out.String(), err)
	}
}
