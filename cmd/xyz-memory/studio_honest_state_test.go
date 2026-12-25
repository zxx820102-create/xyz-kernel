package main

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The window behind the page was closed: the page must say so and keep the
// words, not show "saving" for ever (walked through in a browser as well).
func TestPageSaysWhenTheProgramIsGone(t *testing.T) {
	for _, s := range []string{
		"} catch (_) { lost(); $('msg').textContent = T().notSaved; return; }",
		"try { r = await fetch(url); } catch (_) { lost(); return; }",
		"catch (_) { lost(); say(T().notSaved); return; }",
		"if (e instanceof TypeError) lost();",
		"passages.set(m.id, aroundHit(m.snippet));", // the question before forgetting shows the sentence found
		`<div class="tip lost" id="lostBar" role="alert" hidden></div>`,
		// Kept words leave the box; what was typed since stays.
		"if (byHand) takeOut(content);", "if (n.value.startsWith(kept)) n.value = n.value.slice(kept.length)", "draft.start ? '' : draft.box)",
		"if (asked() && !boxIsKept) $('msg').textContent = T().notKeptYet;",
		"picked ? T().noneHere", // a filter that hides an entry is not "never said"
	} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("missing %q", s)
		}
	}
	for _, k := range []string{"lost", "notSaved", "notDone", "forgetting", "allOfIt", "stillFound", "repeated"} {
		for _, lang := range []string{"zh", "en"} {
			i18nLine(t, lang, k)
		}
	}
}

// 298 entries became 152: the page gets the number that is shown only once.
func TestSearchSaysHowManyAreRepeated(t *testing.T) {
	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{8}
	at := time.Date(2026, 4, 8, 1, 2, 3, 0, time.UTC)
	for i, pos := range []string{"a", "b"} {
		raw, err := encodeRows([]record{withMeta(makeRecord("chatgpt", zeroSHA, pos, "user", "同一句"), at, "", "c1")})
		if err != nil || (i == 0 && os.MkdirAll(dir, 0o700) != nil) || seal(filepath.Join(dir, "vol-"+pos+".xyze"), key, raw) != nil {
			t.Fatal("setup", err)
		}
	}
	res, err := searchVaultContext(dir, key, searchOpts{Query: "同一句"})
	if err != nil || res.Total != 1 || res.Repeated != 1 {
		t.Fatalf("total %d, repeated %d, %v", res.Total, res.Repeated, err)
	}
}

// Forgetting a change of mind: the old plan counts again, and the person is told.
func TestForgettingAChangeSaysWhatCountsAgain(t *testing.T) {
	dir, key, _, change := holidayVault(t)
	h := newStudioHandler(dir, key, iconTok)
	rec := iconRequest(h, http.MethodPost, "/api/forget", `{"id":"`+change+`","confirm":true}`, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"again":["国庆想去云南玩一周"]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// An AI opens the room on a computer without a browser: the program must not
// stay behind unseen, and the closing words fit how the room was opened.
func TestRoomOpenedByAnAI(t *testing.T) {
	setTestHome(t)
	_, dir, _, err := prepareStartPaths("")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(launcherEnv, "1")
	t.Setenv(aiOpenedEnv, "1")
	old := openBrowserFn
	defer func() { openBrowserFn = old }()
	openBrowserFn = func(string) error { return errors.New("no browser") }
	var out bytes.Buffer
	if _, _, err := listenStudioAt(dir, [32]byte{}, "127.0.0.1:0", true, &out, true); !errors.Is(err, errNoBrowser) {
		t.Errorf("a room nobody sees goes on running: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, studioSessionFile)); err == nil {
		t.Error("left word of a room that is not open")
	}
	if zh, en := studioStoppedText(dir); !strings.Contains(zh, "对 AI 说「打开我的记忆室」") || !strings.Contains(en, "open my memory room") || strings.Contains(zh, "刚才打开它的那个图标") {
		t.Errorf("%s / %s", zh, en)
	}
	if text := launcherOpenFailed(); !strings.Contains(text, " start\n") || !strings.Contains(text, "终端") {
		t.Errorf("no way out: %s", text)
	}
}
