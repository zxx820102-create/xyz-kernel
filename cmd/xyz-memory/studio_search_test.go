package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func studioSearchHandler(t *testing.T) (h http.Handler, ck *http.Cookie, ids map[string]string) {
	t.Helper()
	old := searchLoc
	searchLoc = testTZ
	t.Cleanup(func() { searchLoc = old })
	dir, key, ids := datedVault(t)
	const tok = "studio-search-test-token-123456"
	h = newStudioHandler(dir, key, tok)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, studioTestRequest(http.MethodGet, "/?token="+tok, nil))
	if len(r.Result().Cookies()) == 0 {
		t.Fatal("no session cookie")
	}
	return h, r.Result().Cookies()[0], ids
}

func studioSearch(t *testing.T, h http.Handler, ck *http.Cookie, query string, wantCode int) vaultSearchResult {
	t.Helper()
	req := studioTestRequest(http.MethodGet, "/api/search?"+query, nil)
	req.AddCookie(ck)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != wantCode {
		t.Fatalf("GET /api/search?%s = %d, want %d: %s", query, rec.Code, wantCode, rec.Body.String())
	}
	var res vaultSearchResult
	if wantCode == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
	}
	return res
}

func TestStudioSearchReturnsSnippetTimeAndWholeText(t *testing.T) {
	h, ck, ids := studioSearchHandler(t)
	res := studioSearch(t, h, ck, "q="+url.QueryEscape("番茄")+"&context=3", 200)
	if len(res.Matches) != 4 {
		t.Fatalf("%v", idsOf(res))
	}
	dated := 0
	for _, m := range res.Matches {
		if h := spansHits(m.Snippet); len(h) != 1 || h[0] != "番茄" {
			t.Fatalf("snippet %v", m.Snippet)
		}
		if _, whole := ids[m.Text]; !whole {
			t.Fatalf("text must stay whole: %q", m.Text)
		}
		if m.Time != "" {
			dated++
		}
	}
	if dated != 3 {
		t.Fatalf("3 of 4 records are dated, got %d", dated)
	}
	def := studioSearch(t, h, ck, "q="+url.QueryEscape("番茄"), 200)
	if len(def.Matches[0].Snippet) == 0 {
		t.Fatal("default context must still give a snippet")
	}
	full := studioSearch(t, h, ck, "q="+url.QueryEscape("番茄")+"&context=0", 200)
	for _, m := range full.Matches {
		if m.Cut || spansText(m.Snippet) != m.Text {
			t.Fatalf("context=0 is the whole text: %+v", m)
		}
	}
	for _, bad := range []string{"context=abc", "context=-1"} {
		studioSearch(t, h, ck, "q=x&"+bad, http.StatusBadRequest)
	}
}

func TestStudioSearchDateWindow(t *testing.T) {
	h, ck, _ := studioSearchHandler(t)
	res := studioSearch(t, h, ck, "q="+url.QueryEscape("番茄")+"&from=2026-11-10&to=2026-11-25", 200)
	if len(res.Matches) != 1 || res.Undated != 1 || !strings.Contains(res.Matches[0].Text, "开花") {
		t.Fatalf("%v undated=%d", idsOf(res), res.Undated)
	}
	res = studioSearch(t, h, ck, "month=2026-12", 200) // 没有词：只按日期窗
	if len(res.Matches) != 1 || !strings.Contains(res.Matches[0].Text, "跨月夜里") {
		t.Fatalf("北京时间 12 月：%v", idsOf(res))
	}
	for _, bad := range []string{"from=2026-02-30", "from=yesterday", "month=2026-1", "from=2026-12-05&to=2026-12-01", "month=2026-11&from=2026-11-02"} {
		studioSearch(t, h, ck, bad, http.StatusBadRequest)
	}
}

func TestStudioSearchAround(t *testing.T) {
	h, ck, ids := studioSearchHandler(t)
	res := studioSearch(t, h, ck, "around="+ids["十一月下旬：番茄开花"]+"&k=1", 200)
	if len(res.Matches) != 3 || !res.Matches[1].Self || res.Matches[0].Self {
		t.Fatalf("%v", idsOf(res))
	}
	studioSearch(t, h, ck, "around="+strings.Repeat("0", 64), http.StatusNotFound)
	studioSearch(t, h, ck, "around=abc", http.StatusNotFound)
}

// 这条接口上没有新旁路：没带登录照样 401。
func TestStudioSearchStillNeedsLogin(t *testing.T) {
	h, _, ids := studioSearchHandler(t)
	for _, q := range []string{"q=x", "month=2026-11", "around=" + ids["十一月初：番茄种下去了"]} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, studioTestRequest(http.MethodGet, "/api/search?"+q, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: %d", q, rec.Code)
		}
	}
}

// 页面：日期窗、片段长度、"看前后"都有名字、跟着语言走，片段用 <mark> 高亮且不走 innerHTML。
func TestStudioSearchUIControls(t *testing.T) {
	for _, id := range []string{"dateFrom", "dateTo", "ctxSel"} {
		if !regexp.MustCompile(`id="`+id+`"[^>]*aria-label="[^"]+"`).MatchString(studioMarkup) && !regexp.MustCompile(`aria-label="[^"]+"[^>]*id="`+id+`"`).MatchString(studioMarkup) {
			t.Fatalf("#%s missing or unnamed", id)
		}
	}
	for _, want := range []string{"createElement('mark')", "m.snippet", "'&around='", "'&from='", "'&context='", "m.time", "m.cut"} {
		if !strings.Contains(studioScript, want) {
			t.Fatalf("script lacks %s", want)
		}
	}
	if strings.Contains(studioScript, "innerHTML = m.") || strings.Contains(studioScript, "innerHTML = s.") {
		t.Fatal("search results must never go through innerHTML")
	}
	for _, key := range []string{"dateFromLabel", "dateToLabel", "ctxLabel", "aroundBtn", "backBtn", "timeUnknown", "dateNote", "showFull", "showSnippet"} {
		if n := len(regexp.MustCompile(`(?m)^\s*`+key+`:\s`).FindAllStringIndex(studioScript, -1)); n != 2 {
			t.Fatalf("i18n key %s found %d times, want zh and en", key, n)
		}
	}
}

func TestStudioMarkContrast(t *testing.T) {
	rules, vars := studioCSS(t)
	d := rules[".text mark"]
	fg, ok1 := cssColor(d["color"], vars)
	bg, ok2 := cssColor(d["background"], vars)
	if !ok1 || !ok2 {
		t.Fatalf("mark needs a plain colour and background: %v", d)
	}
	if r := contrastRatio(fg, bg); r < 4.5 {
		t.Fatalf("highlight %s on %s is %.2f:1", fg, bg, r)
	}
	if r := contrastRatio(bg, "#fcfaf6"); r < 1.1 {
		t.Fatalf("highlight must differ from the card it sits on: %.2f", r)
	}
}
