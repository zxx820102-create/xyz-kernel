package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The batch ways in (import-dir, import-folder, a dropped file) never bring a
// forgotten sentence back; they say how the person does it by hand, for this
// vault.
func checkBlockedNotice(t *testing.T, f forgetFixture, notice string) {
	t.Helper()
	for _, want := range []string{"remember", "亲手", "--key " + shellQuote(f.keyPath), "--dir " + shellQuote(f.dir)} {
		if !strings.Contains(notice, want) {
			t.Fatalf("notice lacks %q: %q", want, notice)
		}
	}
}

func TestImportDirBlocksForgottenAndSaysHow(t *testing.T) {
	f := newForgetFixture(t)
	f.forgetID(t, f.rows[1]["id"])
	raw, err := encodeRows([]record{f.rows[1]})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	notice := captureStderr(t, func() {
		if err := run([]string{"import-dir", "--key", f.keyPath, "--dir", f.dir}, bytes.NewReader(raw), &out, false, false); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out.String(), "added=0 skipped=1") || f.readsText(t, f.rows[1]["text"]) {
		t.Fatalf("import-dir brought it back: %q", out.String())
	}
	checkBlockedNotice(t, f, notice)
}

func TestImportFolderBlocksForgottenAndSaysHow(t *testing.T) {
	f := newForgetFixture(t)
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.md"), []byte(rememberedText), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"import-folder", "--key", f.keyPath, "--dir", f.dir, "--from", src, "--source", "text"}
	if err := run(args, nil, &bytes.Buffer{}, false, false); err != nil {
		t.Fatal(err)
	}
	rows, _ := parseDirectInput("text", "a.md", []byte(rememberedText))
	f.forgetID(t, rows[0]["id"])
	notice := captureStderr(t, func() {
		if err := run(args, nil, &bytes.Buffer{}, false, false); err != nil {
			t.Fatal(err)
		}
	})
	if f.readsText(t, rememberedText) {
		t.Fatal("import-folder brought it back")
	}
	checkBlockedNotice(t, f, notice)
}

// A dropped file is blocked; the note box (by_hand) is the person typing.
func TestStudioDropBlockedNoteBoxAllowed(t *testing.T) {
	f := newForgetFixture(t)
	id, _, _ := f.remember(t, rememberedText)
	f.forgetID(t, id)
	const tok = "studio-resave-test-token-123456"
	h := newStudioHandler(f.dir, f.key, tok)
	post := func(extra string) string {
		body := `{"source":"text","filename":"note.md","content":"` + rememberedText + `"` + extra + `}`
		req := studioTestRequest(http.MethodPost, "/api/import", strings.NewReader(body))
		req.Header.Set("X-XYZ-Memory-Token", tok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("import = %d %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	if got := post(""); !strings.Contains(got, `"blocked_forgotten":1`) || !strings.Contains(got, `"added":0`) || f.readsText(t, rememberedText) {
		t.Fatalf("dropped file: %s", got)
	}
	if got := post(`,"by_hand":true`); !strings.Contains(got, `"resaved":1`) || !strings.Contains(got, `"added":1`) || !f.readsText(t, rememberedText) {
		t.Fatalf("note box: %s", got)
	}
	for _, s := range []string{"by_hand: !!byHand", "T().resaved", "T().blockedForgotten"} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("page lacks %q", s)
		}
	}
}
