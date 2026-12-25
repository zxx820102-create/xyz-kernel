package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const iconTok = "icon-tok-1234567890"

func iconRequest(h http.Handler, method, path, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	req := studioTestRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-XYZ-Memory-Token", iconTok)
	req.Header.Set("Origin", "http://localhost")
	req.Header.Set("Content-Type", "application/json")
	if edit != nil {
		edit(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Opening the page, looking at the state, a request without the token or from another page:
// none of them may put anything on the desktop. Only the person's own press does.
func TestStudioIconOnlyOnRequest(t *testing.T) {
	vault, desk := iconRoom(t)
	h := newStudioHandler(vault, [32]byte{7}, iconTok)
	const path, add = "/api/desktop-icon", `{"action":"add"}`
	for name, c := range map[string]struct {
		method, path, body string
		code               int
		edit               func(*http.Request)
	}{
		"page":         {http.MethodGet, "/", "", 200, func(r *http.Request) { r.AddCookie(&http.Cookie{Name: studioCookieName, Value: iconTok}) }},
		"look":         {http.MethodGet, path, "", 200, nil},
		"no token":     {http.MethodPost, path, add, 401, func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }},
		"no token GET": {http.MethodGet, path, "", 401, func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }},
		"other page":   {http.MethodPost, path, add, 403, func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:9999") }},
		"plain form":   {http.MethodPost, path, add, 400, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }},
		"bad action":   {http.MethodPost, path, `{"action":"overwrite"}`, 400, nil},
		"other method": {http.MethodPut, path, add, 401, nil},
	} {
		if rec := iconRequest(h, c.method, c.path, c.body, c.edit); rec.Code != c.code {
			t.Errorf("%s: %d, want %d: %s", name, rec.Code, c.code, rec.Body)
		}
	}
	if e, _ := os.ReadDir(desk); len(e) != 0 {
		t.Fatalf("the desktop was written to without the button: %v", e)
	}
	if rec := iconRequest(h, http.MethodPost, path, add, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"ready"`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	icon, _, _ := planIcon(vault)
	b, err := os.ReadFile(icon)
	if err != nil || strings.Contains(string(b), iconTok) || strings.Contains(string(b), "token") || strings.Contains(string(b), "owner.key") {
		t.Fatalf("the icon must hold no token and no key: %v %q", err, b)
	}
	if rec := iconRequest(h, http.MethodPost, path, `{"action":"remove"}`, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"absent"`) {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if e, _ := os.ReadDir(desk); len(e) != 0 {
		t.Fatalf("remove left something: %v", e)
	}
}

// The closing words say how to come back: the icon once there is one, else a line to paste.
func TestStudioStopSaysHowToReturn(t *testing.T) {
	t.Setenv(launcherEnv, "")
	vault, _ := iconRoom(t)
	stop := func() (m map[string]string) {
		rec := iconRequest(newStudioHandler(vault, [32]byte{7}, iconTok), http.MethodPost, "/api/shutdown", "{}", nil)
		raw := map[string]any{}
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		zh, _ := raw["message_zh"].(string)
		en, _ := raw["message_en"].(string)
		return map[string]string{"zh": zh, "en": en}
	}
	cmd := "\n" + cmdQuote(testExe("my tools", "xyz-memory")) + " start"
	if m := stop(); !strings.Contains(m["zh"], "下次回来：打开终端") || !strings.HasSuffix(m["zh"], cmd) || !strings.HasSuffix(m["en"], cmd) {
		t.Fatalf("without an icon the command must stand on its own line: %q", m)
	}
	wantIcon(t, vault, "add", iconReady)
	if m := stop(); !strings.Contains(m["zh"], "双击桌面上的「星际疗愈（内测）」图标") || !strings.Contains(m["en"], "double-click") || strings.Contains(m["zh"]+m["en"], " start") {
		t.Fatalf("with the icon, no command line: %q", m)
	}
	// The program has moved: the old icon opens nothing, so it is not the way back.
	fakeExecutable(t, testExe("elsewhere", "xyz-memory"))
	if m := stop(); strings.Contains(m["zh"], "图标") || !strings.HasSuffix(m["zh"], " start") {
		t.Fatalf("an icon that no longer works was given as the way back: %q", m)
	}
	// Opened from the icon, then the icon was taken away.
	t.Setenv(launcherEnv, "1")
	wantIcon(t, vault, "remove", iconAbsent)
	defer iconRemoved.Store(false)
	if m := stop(); strings.Contains(m["zh"], "双击") || !strings.HasSuffix(m["zh"], " start") {
		t.Fatalf("sent back to an icon that is gone: %q", m)
	}
}

func TestStudioReturnPageCopy(t *testing.T) {
	for _, k := range []string{"stopNoIcon", "stopDraft", "iconAsk", "iconAdd", "iconRemove", "iconWait", "iconReady", "iconLinux", "iconOld", "iconTaken", "iconTemp", "iconFail"} {
		for _, lang := range []string{"zh", "en"} {
			i18nLine(t, lang, k)
		}
	}
	// The icon is the first thing offered on the page itself, before the settings, and the beta notice says where to back up.
	offer := strings.Index(studioScript, "if (iconInfo.state === 'absent') return [T().iconAsk, T().iconAdd,")
	if offer < 0 || offer > strings.Index(studioScript, "if (backup === '') return [") || strings.Index(studioHTML, `id="nudge"`) > strings.Index(studioHTML, `id="settings"`) ||
		!strings.Contains(i18nLine(t, "zh", "beta"), "怎么备份：点右上角的「设置」，打开「备份与换电脑」") || !strings.Contains(i18nLine(t, "en", "beta"), `press Settings at the top right, then "Back up and move"`) {
		t.Error("return button or key backup hint is hidden")
	}
	// Closing: the question reminds a person without an icon, and what stays on screen is only how to come back.
	stop := studioHTML[strings.Index(studioHTML, "$('stopStudioBtn').onclick"):]
	stop = stop[:strings.Index(stop, "\n};")]
	for _, want := range []string{"iconInfo.state === 'absent' ? T().stopNoIcon", "(unsaved() && !boxIsKept) || halfDone() ? T().stopDraft", "'#room, #settings, .hdr-right", "$('stoppedCard').hidden = false"} {
		if !strings.Contains(stop, want) {
			t.Errorf("stop handler lacks %q", want)
		}
	}
	if strings.Contains(studioHTML, "xyz_key_tip_seen") {
		t.Error("知道了 must not hide the only way to the key backup for good")
	}
}

// key-split: stdout stays the three lines; the terminal also says what they are, where each
// goes and the exact command that brings the key back. The command is then really run.
func TestKeySplitGuide(t *testing.T) {
	base := filepath.Join(t.TempDir(), "my room")
	kp, vault, _, err := prepareStartPaths(base)
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := encodeRows([]record{makeRecord("text", strings.Repeat("a", 64), "0", "user", "fictional note")})
	if err != nil || seal(filepath.Join(vault, "vol-test.xyze"), key, raw) != nil {
		t.Fatal("seal")
	}
	var out, guide bytes.Buffer
	old := keySplitGuideOut
	keySplitGuideOut = &guide
	defer func() { keySplitGuideOut = old }()
	if err := run([]string{"key-split", "--key", kp}, strings.NewReader(""), &out, false, true); err != nil {
		t.Fatal(err)
	}
	shares := strings.Split(strings.TrimSpace(out.String()), "\n")
	g := guide.String()
	for _, want := range []string{"钥匙的 3 份备份", "任意 2 份", "一张放家里", "最信任的家人或朋友", "以后怎么恢复", "别发给 AI", vault, "3 backup shares", "one at home", "To recover later"} {
		if !strings.Contains(g, want) {
			t.Errorf("guide misses %q:\n%s", want, g)
		}
	}
	if len(shares) != 3 || strings.Contains(g, shares[0][len("share-1: "):]) {
		t.Fatalf("stdout must stay three lines, and the guide must not repeat them: %q", out.String())
	}
	want := "key-recover --key " + shellQuote(kp) + " --dir " + shellQuote(vault) + " --s1 第一张 --s2 第二张\n"
	if !strings.Contains(g, want) {
		t.Fatalf("guide misses the exact command %q:\n%s", want, g)
	}
	// As on a new computer where the program was opened first: a new key is in the way.
	// The refusal must say what the guide says, rename it, and then the command works.
	again := []string{"key-recover", "--key", kp, "--dir", vault, "--s1", shares[2][len("share-3: "):], "--s2", shares[0][len("share-1: "):]}
	if err := run(again, strings.NewReader(""), &out, false, false); err == nil || !strings.Contains(err.Error(), "改个名字") || !strings.Contains(g, "新生成的 owner.key 和它旁边的 vault 文件夹都改个名字") || !strings.Contains(g, "rename the new owner.key and the vault folder") {
		t.Fatalf("a new key in the way must be explained: %v\n%s", err, g)
	}
	if err := os.Rename(kp, kp+".new"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run(again, strings.NewReader(""), &out, false, false); err != nil {
		t.Fatalf("the command in the guide does not work: %v", err)
	}
	if !strings.Contains(out.String(), "钥匙找回来了") || strings.Contains(out.String(), " start") {
		t.Errorf("say it worked, and no bare start for a vault kept elsewhere: %q", out.String())
	}

	if got, err := loadKey(kp); err != nil || got != key {
		t.Fatalf("recovered key differs: %v", err)
	}
	// The page shows the same words.
	rec := iconRequest(newStudioHandler(vault, key, iconTok), http.MethodPost, "/api/key/split", "", nil)
	var d map[string]any
	if json.Unmarshal(rec.Body.Bytes(), &d) != nil || !strings.Contains(g, d["guide_zh"].(string)) || !strings.Contains(g, d["guide_en"].(string)) {
		t.Fatalf("page guide differs: %s", rec.Body)
	}
}

// A key kept on its own has no vault beside it: the guide must not name a folder that is not there.
func TestKeySplitGuideNamesNoMissingFolder(t *testing.T) {
	var out, guide bytes.Buffer
	old := keySplitGuideOut
	keySplitGuideOut = &guide
	defer func() { keySplitGuideOut = old }()
	dir := t.TempDir()
	if err := runKeySplit(filepath.Join(dir, "my.key"), [32]byte{9}, &out); err != nil {
		t.Fatal(err)
	}
	if g := guide.String(); strings.Contains(g, filepath.Join(dir, "vault")) || !strings.Contains(g, "VAULT_FOLDER") {
		t.Fatalf("names a folder that does not exist:\n%s", g)
	}
}
