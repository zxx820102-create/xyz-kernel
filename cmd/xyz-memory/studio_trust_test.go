package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func TestStudioTrustProofEmptyValidAndTampered(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	tok := "test-trust-token"
	h := newStudioHandler(dir, key, tok)

	// Unauthenticated request must be rejected.
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/trust", nil)
	reqUnauth.Host = "127.0.0.1:8798"
	recUnauth := httptest.NewRecorder()
	h.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recUnauth.Code)
	}

	getTrust := func() studioTrustProof {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/trust", nil)
		req.Host = "127.0.0.1:8798"
		req.Header.Set("X-XYZ-Memory-Token", tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var p studioTrustProof
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatalf("decode trust proof: %v", err)
		}
		return p
	}

	// 1. Empty vault is verified and clean.
	p0 := getTrust()
	if !p0.VerifiedOK || !p0.LoopbackOnly || p0.Volumes != 0 || p0.Records == nil || *p0.Records != 0 {
		t.Fatalf("unexpected empty trust proof: %+v", p0)
	}

	// 2. Write one real encrypted record and verify.
	rows, err := parseDirectInput("text", "first-star.md", []byte("我的记忆属于我自己"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	p1 := getTrust()
	if !p1.VerifiedOK || p1.Volumes != 1 || p1.VerifiedVolumes != 1 || p1.FailedVolumes != 0 || p1.Records == nil || *p1.Records != 1 {
		t.Fatalf("unexpected valid trust proof: %+v", p1)
	}

	// 3. Flip 1 byte in the encrypted volume — trust proof MUST fail closed.
	vols, err := listVaultVolumes(dir)
	if err != nil || len(vols) != 1 {
		t.Fatalf("expected 1 volume, got %v (%v)", vols, err)
	}
	raw, err := os.ReadFile(vols[0])
	if err != nil || len(raw) < 20 {
		t.Fatalf("read volume: %v", err)
	}
	raw[len(raw)-5] ^= 0xFF
	if err := os.WriteFile(vols[0], raw, 0o600); err != nil {
		t.Fatal(err)
	}
	p2 := getTrust()
	if p2.VerifiedOK || p2.FailedVolumes != 1 || p2.VerifiedVolumes != 0 || p2.Records != nil {
		t.Fatalf("expected tamper detection failure, got %+v", p2)
	}
}

func TestStudioRootIncludesTrustAndWelcomeOverlay(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	tok := "root-check-token"
	h := newStudioHandler(dir, key, tok)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "xyzTrustDock") || !strings.Contains(body, "/api/trust") {
		t.Fatalf("root HTML missing trust & welcome overlay")
	}
}

// 一卷读不出时：记忆条数不能报成 0（应为 null），要点出是哪一卷（只给文件名）。
func TestStudioTrustUnreadableVolumeIsNotZeroRecords(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	tok := "unread-token"
	h := newStudioHandler(dir, key, tok)
	for _, s := range []string{"第一句 虚构的记忆甲", "第二句 虚构的记忆乙"} {
		rows, err := parseDirectInput("text", "n.md", []byte(s))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ingestRecords(dir, key, rows, 1, true); err != nil {
			t.Fatal(err)
		}
	}
	vols, err := listVaultVolumes(dir)
	if err != nil || len(vols) < 2 {
		t.Fatalf("want 2+ volumes, got %v (%v)", vols, err)
	}
	raw, err := os.ReadFile(vols[0])
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-5] ^= 0xFF
	if err := os.WriteFile(vols[0], raw, 0o600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/trust", nil)
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, "\"records\":null") {
		t.Fatalf("records must be null when a volume cannot be read: %s", body)
	}
	if !strings.Contains(body, filepath.Base(vols[0])) {
		t.Fatalf("failed_files must name the bad volume: %s", body)
	}
	if strings.Contains(body, dir) {
		t.Fatalf("reply must carry file names only, not the directory: %s", body)
	}
	if strings.Contains(body, "虚构") {
		t.Fatalf("reply leaked memory text: %s", body)
	}
}

// ---- 以下两条测试由 r3 补：第三种失败、以及真跑页面脚本（不只查字面量） ----

// 每一卷都打得开，但同一条记录在两卷里对不上：不能说成「有 0 卷打不开」，要单独成一类（stats_error）。
func TestStudioTrustConflictIsNotUnopenable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	key := [32]byte{9}
	for i, text := range []string{"虚构的原文甲", "虚构的原文乙被改过"} {
		rec := makeRecord("text", zeroSHA, "dup#0", "note", "虚构的原文甲") // 同一个 id
		rec["text"] = text                                            // 正文在两卷里不一样
		raw, err := encodeRows([]record{rec})
		if err != nil {
			t.Fatal(err)
		}
		if err := seal(filepath.Join(dir, fmt.Sprintf("vol-%04d.xyze", i+1)), key, raw); err != nil { // antibody-ok: 要造「同 id 正文不同」的两卷，产品写入命令会按 errDirConflict 拒绝，只能直接封卷
			t.Fatal(err)
		}
	}
	p := computeStudioTrust(dir, key)
	if p.Volumes != 2 || p.VerifiedVolumes != 2 || p.FailedVolumes != 0 || len(p.FailedFiles) != 0 {
		t.Fatalf("both volumes open, so none may be reported as unopenable: %+v", p)
	}
	if !p.StatsError || p.Records != nil || p.VerifiedOK {
		t.Fatalf("a record that differs between volumes must be stats_error with no count and not verified: %+v", p)
	}
	good := computeStudioTrust(t.TempDir(), key)
	if good.StatsError {
		t.Fatalf("an empty vault is not a stats error: %+v", good)
	}
}

const studioTrustNodeHarness = `const fs = require('fs');
const data = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
function el(id) { return { id: id, textContent: '', style: {}, children: [], attrs: {}, onclick: null,
  setAttribute: function (k, v) { this.attrs[k] = v; }, replaceChildren: function () { this.children = []; this.textContent = ''; },
  appendChild: function (c) { this.children.push(c); }, addEventListener: function () {} }; }
const cases = data.cases;
(async function () {
  const out = [];
  for (const lang of ['zh', 'en']) {
    for (const name of Object.keys(cases)) {
      const els = {};
      const document = { getElementById: function (id) { return (els[id] = els[id] || el(id)); }, createElement: function () { return el('div'); } };
      let fetchCalls = 0;
      const fetch = async function () { fetchCalls++; return { ok: true, status: 200, json: async function () { return cases[name]; } }; };
      const run = new Function('document', 'fetch', 'LANG', data.i18n + '\nlet lang = LANG;\nconst T = () => I18N[lang];\n' + data.overlay);
      run(document, fetch, lang);
      const loadCalls = fetchCalls, shown = els.xyzTrustCard.style.display || '';
      els.xyzBtnTrust.onclick();
      await new Promise(function (r) { setTimeout(r, 20); });
      out.push({ lang: lang, name: name, loadCalls: loadCalls, shownAtLoad: shown, clickCalls: fetchCalls,
        lines: els.xyzTrustBody.children.map(function (c) { return c.textContent; }) });
    }
  }
  console.log(JSON.stringify(out));
})();
`

// 真跑浮层脚本（node 加最小 DOM 桩），守三件事：页面加载时不去打 /api/trust 也不自己弹出（只按下小钮才核对）；
// 三种回复各说各的话（坏卷点名；两份对不上单独一句，不说「有 0 卷打不开」；全好说好）。
// 本机没有 node 时：CI 里算失败，本机只跳过（GitHub 的三个系统镜像自带 node）。
func TestStudioTrustOverlayRealScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("node is required on CI to run the overlay script: %v", err)
		}
		t.Skip("node not installed; the overlay script is only string-checked here")
	}
	i18nStart := strings.Index(studioScriptI18N, "const I18N = {")
	i18nEnd := strings.Index(studioScriptI18N, "let lang = (function")
	s0 := strings.Index(studioTrustWelcomeHTML, "<script>")
	s1 := strings.Index(studioTrustWelcomeHTML, "</script>")
	if i18nStart < 0 || i18nEnd < i18nStart || s0 < 0 || s1 < s0 {
		t.Fatalf("cannot cut the dictionary or the overlay script out of the page")
	}
	cases := map[string]studioTrustProof{}
	three := 3
	cases["conflict"] = studioTrustProof{LoopbackOnly: true, Cipher: "AES-256-GCM", Volumes: 3, VerifiedVolumes: 3, FailedFiles: []string{}, StatsError: true}
	cases["badvol"] = studioTrustProof{LoopbackOnly: true, Cipher: "AES-256-GCM", Volumes: 3, VerifiedVolumes: 2, FailedVolumes: 1, FailedFiles: []string{"vol-bad.xyze"}}
	cases["ok"] = studioTrustProof{LoopbackOnly: true, Cipher: "AES-256-GCM", Volumes: 3, VerifiedVolumes: 3, FailedFiles: []string{}, Records: &three, VerifiedOK: true}
	raw, err := json.Marshal(map[string]any{
		"i18n":    studioScriptI18N[i18nStart:i18nEnd],
		"overlay": studioTrustWelcomeHTML[s0+len("<script>") : s1],
		"cases":   cases,
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dataPath, jsPath := filepath.Join(dir, "data.json"), filepath.Join(dir, "h.cjs")
	if err := os.WriteFile(dataPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsPath, []byte(studioTrustNodeHarness), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, jsPath, dataPath).CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, out)
	}
	var runs []struct {
		Lang, Name  string
		LoadCalls   int
		ShownAtLoad string
		ClickCalls  int
		Lines       []string
	}
	if err := json.Unmarshal(out, &runs); err != nil {
		t.Fatalf("harness output: %v\n%s", err, out)
	}
	if len(runs) != 6 {
		t.Fatalf("want 6 runs (2 languages x 3 replies), got %d", len(runs))
	}
	for _, r := range runs {
		if r.LoadCalls != 0 || r.ShownAtLoad == "block" {
			t.Fatalf("%s/%s: the page must not fetch /api/trust or open the card on load (fetches %d, card %q)", r.Lang, r.Name, r.LoadCalls, r.ShownAtLoad)
		}
		if r.ClickCalls != 1 {
			t.Fatalf("%s/%s: pressing the pill must check exactly once, got %d", r.Lang, r.Name, r.ClickCalls)
		}
		all := strings.Join(r.Lines, "\n")
		head := ""
		if len(r.Lines) > 0 {
			head = r.Lines[0]
		}
		switch r.Name {
		case "conflict":
			want := map[string]string{"zh": "对不上", "en": "differs between two volumes"}[r.Lang]
			if !strings.Contains(head, want) || strings.Contains(all, "有 0 卷") || strings.Contains(all, "0 volume(s)") {
				t.Fatalf("%s/conflict: must say the records differ, not that 0 volumes will not open: %q", r.Lang, all)
			}
		case "badvol":
			if !strings.Contains(head, "vol-bad.xyze") {
				t.Fatalf("%s/badvol: must name the bad volume: %q", r.Lang, head)
			}
		case "ok":
			if strings.Contains(head, "⚠️") || !strings.Contains(all, "3") {
				t.Fatalf("%s/ok: a healthy vault must not warn and must show the count: %q", r.Lang, all)
			}
		}
	}
}
