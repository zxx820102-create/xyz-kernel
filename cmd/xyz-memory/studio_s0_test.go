package main

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// S0 / RED P1-4: the double-click launcher holds one fixed command and no token,
// and installs only with an explicit --beta (RED P0-2).
func TestStudioLauncherNoToken(t *testing.T) {
	if _, err := runOut(t, "install-launcher"); !errors.Is(err, errLauncherBeta) {
		t.Fatalf("install-launcher without --beta: %v", err)
	}
	if _, err := runOut(t, "install-launcher", "--beta", "x"); !errors.Is(err, errUsage) {
		t.Fatalf("extra args: %v", err)
	}
	desk := t.TempDir()
	exe := "/Apps/it's here/xyz-memory"
	var out bytes.Buffer
	if err := installLauncher(desk, exe, &out); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(desk, launcherFileName)
	b, err := os.ReadFile(p)
	if err != nil || string(b) != launcherScript(exe) {
		t.Fatalf("launcher %q %v", b, err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || lines[0] != "#!/bin/sh" || !strings.HasSuffix(lines[1], " start") || strings.Contains(string(b), "token") {
		t.Fatalf("launcher must be one fixed command without a token: %q", b)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("launcher not executable: %v", fi.Mode())
	}
	out.Reset()
	if err := os.WriteFile(p, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installLauncher(desk, exe, &out); err != nil || !strings.Contains(out.String(), "没有改动") {
		t.Fatalf("existing file: %v %q", err, out.String())
	}
	if b, _ := os.ReadFile(p); string(b) != "mine" {
		t.Fatal("an existing desktop file was overwritten")
	}
	if runtime.GOOS != "windows" {
		home := t.TempDir()
		t.Setenv("HOME", home)
		if _, err := runOut(t, "install-launcher", "--beta"); err == nil {
			t.Fatal("a missing Desktop folder must be an error, not a silent mkdir")
		}
		if err := os.Mkdir(filepath.Join(home, "Desktop"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got, err := runOut(t, "install-launcher", "--beta"); err != nil || !strings.Contains(got, "已放到桌面") {
			t.Fatalf("install-launcher --beta: %v %q", err, got)
		}
	}
	if sh, err := exec.LookPath("sh"); err == nil {
		got, err := exec.Command(sh, "-c", "printf %s "+shellQuote(exe)).Output()
		if err != nil || string(got) != exe {
			t.Fatalf("quoting: %q %v", got, err)
		}
	}
}

// RED P1-4: in launcher mode neither the fresh start nor the reuse path prints
// the token URL; the browser still gets it.
func TestStudioLauncherStdoutNoToken(t *testing.T) {
	t.Setenv(launcherEnv, "1")
	t.Setenv("XYZ_MEMORY_NO_OPEN", "1")
	if !shouldAutoOpen(false, false) {
		t.Fatal("launcher mode must open the browser")
	}
	var opened []string
	old := openBrowserFn
	defer func() { openBrowserFn = old }()
	openBrowserFn = func(u string) error { opened = append(opened, u); return nil }
	dir := t.TempDir()
	var key [32]byte
	var out bytes.Buffer
	srv, ln, err := listenStudio(dir, key, "", &out, true)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	if !tryReuseRunningStudio(dir, &out, true) {
		t.Fatal("reuse failed")
	}
	if len(opened) != 2 {
		t.Fatalf("opened %v", opened)
	}
	u, _ := url.Parse(opened[0])
	tok := u.Query().Get("token")
	if tok == "" || !strings.Contains(opened[1], tok) {
		t.Fatalf("browser must get the token URL: %v", opened)
	}
	if s := out.String(); strings.Contains(s, tok) || strings.Contains(s, "token=") || !strings.Contains(s, launcherReady) || !strings.Contains(s, launcherReused) {
		t.Fatalf("stdout leaks or lacks the plain line: %q", s)
	}
	openBrowserFn = func(string) error { return errors.New("no browser") }
	out.Reset()
	_, ln2, err := listenStudio(dir, key, "127.0.0.1:0", &out, true)
	if err != nil {
		t.Fatal(err)
	}
	ln2.Close()
	if s := out.String(); strings.Contains(s, "token=") || !strings.Contains(s, launcherOpenFailed()) || strings.Contains(s, launcherReady) {
		t.Fatalf("browser failure must not fall back to the token: %q", s)
	}
}

// Words that overclaim; shared by the Studio-copy test and the exported-excerpt header test.
var overclaimWords = []string{"加密", "aes-", "永不", "永远", "绝对", "零上传", "零泄露", "0 b 上传", "0 b uploaded", "安全交接", "safe handoff",
	"100% ", "已自动遮蔽", "无法解密", "encrypt", "never leave", "never upload", "zero-upload", "absolutely", "forever",
	"复活", "resurrect", "治愈", "治疗", "疗效", "治病", " cure"}

// RED P1-5: no overclaims anywhere in Studio copy (PLAN: no "encrypted" before audit).
func TestStudioCopyNoOverclaim(t *testing.T) {
	all := strings.ToLower(studioHTML + studioUnauthorizedText() + launcherReady + launcherReused + launcherOpenFailed() + launcherNeedBeta)
	for _, w := range overclaimWords {
		if strings.Contains(all, w) {
			t.Errorf("overclaim %q still in Studio copy", w)
		}
	}
	if !strings.Contains(studioHTML, "存到这台电脑里") || !strings.Contains(studioHTML, "Save on this computer") {
		t.Error("save button must say plainly where it goes")
	}
}

func i18nLine(t *testing.T, lang, key string) string {
	t.Helper()
	block := studioHTML[strings.Index(studioHTML, "\n  "+lang+": {"):]
	block = block[:strings.Index(block, "\n  }")]
	i := strings.Index(block, "\n    "+key+": ")
	if i < 0 {
		t.Fatalf("i18n %s.%s missing", lang, key)
	}
	line := block[i+1:]
	return line[:strings.Index(line, "\n")]
}

// S0: what a family member sees first has no computer words; the rest sits behind 更多.
func TestStudioHomeNoInternalWords(t *testing.T) {
	for _, k := range []string{"title", "sub", "drop", "notePh", "save", "searchPh", "emptyFirst", "stats", "copy", "wisdom", "failed", "betaTitle", "beta", "betaAck", "betaFirst", "more"} {
		for _, lang := range []string{"zh", "en"} {
			line := strings.ToLower(i18nLine(t, lang, k))
			for _, w := range []string{"aes", "加密", "卷", "mcp", "json", "127.0.0.1", "卡带", "胶囊", "merkle", "token", "口令", "vol", "encrypt", "cartridge", "capsule", "loopback", "主权"} {
				if strings.Contains(line, w) {
					t.Errorf("%s.%s has internal word %q: %s", lang, k, w, line)
				}
			}
		}
	}
	for _, want := range []string{"[hidden] { display:none !important; }", `id="connectAIBtn" hidden`, `<div class="tip" id="keyTip" hidden>`, `id="cosmosCard" hidden`,
		`id="moreBtn" aria-expanded="false"`, "$('moreBtn').textContent = t.more;", "document.title = t.title;"} {
		if !strings.Contains(studioHTML, want) {
			t.Errorf("missing %q", want)
		}
	}
	if !strings.Contains(studioHTML, "<h1 id=\"tTitle\">"+studioNameZH+"</h1>") || strings.Contains(studioHTML, "{名}") || strings.Contains(studioHTML, "{NAME}") {
		t.Error("title slot not filled")
	}
}

// RED P0-2 / P2-7: nothing is written until the person presses 我知道这是内测, every
// time the page opens; the notice says plainly that this computer is the trust boundary.
func TestStudioBetaNoticeBeforeGate(t *testing.T) {
	card, drop := strings.Index(studioHTML, `<section class="card" id="betaCard" aria-labelledby="tBetaTitle">`), strings.Index(studioHTML, `id="drop"`)
	if card < 0 || drop < 0 || card > drop || !strings.Contains(studioHTML, `<button class="primary" id="betaAckBtn">我知道这是内测</button>`) {
		t.Fatal("beta notice with its button must come before the import area")
	}
	fn := studioHTML[strings.Index(studioHTML, "async function importPayload("):]
	fn = fn[:strings.Index(fn, "\n}\n")]
	gate, post := strings.Index(fn, "if (!betaAck) {"), strings.Index(fn, "fetch('/api/import'")
	if gate < 0 || post < 0 || gate > post || !strings.Contains(fn[gate:post], "T().betaFirst") || !strings.Contains(fn[gate:post], "return;") {
		t.Fatalf("importPayload must stop before posting until acknowledged: %q", fn)
	}
	// Asked on the spot, it shows the whole notice; both ways of saving go through it.
	for _, want := range []string{"if (!askBeta()) { ", "&& !betaAck && !askBeta()) { say(", "confirm(T().betaTitle + '\\n\\n' + T().beta + '\\n\\n' + T().betaAsk)",
		"let betaAck = false;", "坐到这台已登录电脑前的人", "Anyone sitting at this logged-in computer", "$('betaAckBtn').textContent = t.betaAck;", "$('tBeta').textContent = t.beta;"} {
		if !strings.Contains(studioHTML, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(studioHTML, "xyz_beta") {
		t.Error("the acknowledgement must live only in page memory")
	}
	for _, k := range []string{"betaTitle:", "beta:", "betaAck:", "betaFirst:", "betaAsk:", "betaOk:", "more:"} {
		if strings.Count(studioHTML, "\n    "+k) != 2 {
			t.Errorf("i18n key %s must exist in both zh and en", k)
		}
	}
}
