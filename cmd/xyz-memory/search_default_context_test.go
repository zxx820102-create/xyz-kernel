package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 一条长记录：命中词「星球」前后各 500 个字。数「前」「后」就是数前后文留了多少字。
const longSide = 500

func longVault(t *testing.T) (dir string, key [32]byte, whole string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	key = [32]byte{7}
	whole = strings.Repeat("前", longSide) + "星球" + strings.Repeat("后", longSide)
	raw, err := encodeRows([]record{makeRecord("text", zeroSHA, "long", "note", whole)})
	if err != nil {
		t.Fatal(err)
	}
	if err := seal(filepath.Join(dir, "vol-20261201T100000Z-ffff0001.xyze"), key, raw); err != nil {
		t.Fatal(err)
	}
	return
}

// sides 数命中词两侧各留了几个字，e 是片段里「…」的个数。
func sides(s string) (before, after, e int) {
	return strings.Count(s, "前"), strings.Count(s, "后"), strings.Count(s, "…")
}

func cliSearch(t *testing.T, dir string, key [32]byte, extra ...string) string {
	t.Helper()
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	args := append([]string{"search", "星球", "--key", kp, "--dir", dir}, extra...)
	var out bytes.Buffer
	if err := run(args, strings.NewReader(""), &out, false, true); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// 具名回归：命令行默认命中处前后各 defaultContext(=200) 个字，两头用「…」标出截断；-c N 真的生效；-c 0 是整条。
// 钉住：默认悄悄改小、-c 被忽略、片段直接给整条，这三种都会变红。
func TestSearchDefaultContextIsAbout200(t *testing.T) {
	if defaultContext != 200 {
		t.Fatalf("default context is part of the feature (about 200 characters), got %d", defaultContext)
	}
	dir, key, _ := longVault(t)
	if b, a, e := sides(cliSearch(t, dir, key)); b != 200 || a != 200 || e != 2 {
		t.Fatalf("default: want 200 before, 200 after, 2 ellipses; got %d %d %d", b, a, e)
	}
	if b, a, e := sides(cliSearch(t, dir, key, "-c", "20")); b != 20 || a != 20 || e != 2 {
		t.Fatalf("-c 20: got %d %d %d", b, a, e)
	}
	if b, a, e := sides(cliSearch(t, dir, key, "-c", "300")); b != 300 || a != 300 || e != 2 {
		t.Fatalf("-c 300: got %d %d %d", b, a, e)
	}
	if b, a, e := sides(cliSearch(t, dir, key, "-c", "0")); b != longSide || a != longSide || e != 0 {
		t.Fatalf("-c 0 is the whole record: got %d %d %d", b, a, e)
	}
}

// 具名回归：Studio 搜索接口默认片段约 200 字（Cut=true，不是整条），context= 参数真的生效，context=0 才是整条；text 始终整条。
func TestStudioSearchDefaultContextIsAbout200(t *testing.T) {
	dir, key, whole := longVault(t)
	const tok = "studio-ctx-test-token-1234567890"
	h := newStudioHandler(dir, key, tok)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, studioTestRequest(http.MethodGet, "/?token="+tok, nil))
	if len(r.Result().Cookies()) == 0 {
		t.Fatal("no session cookie")
	}
	ck := r.Result().Cookies()[0]
	get := func(q string) vaultSearchItem {
		req := studioTestRequest(http.MethodGet, "/api/search?q="+q, nil)
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var res vaultSearchResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || len(res.Matches) != 1 {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body.String())
		}
		return res.Matches[0]
	}
	for _, c := range []struct {
		q    string
		side int
		cut  bool
	}{
		{"星球", 200, true}, // 不给 context：默认约 200
		{"星球&context=20", 20, true},
		{"星球&context=300", 300, true},
		{"星球&context=0", longSide, false},
	} {
		m := get(c.q)
		b, a, _ := sides(spansText(m.Snippet))
		if b != c.side || a != c.side || m.Cut != c.cut {
			t.Fatalf("%s: want %d each side, cut=%v; got %d %d cut=%v", c.q, c.side, c.cut, b, a, m.Cut)
		}
		if m.Text != whole || utf8.RuneCountInString(m.Text) != 2*longSide+2 {
			t.Fatalf("%s: text must stay the whole record", c.q)
		}
		if hits := spansHits(m.Snippet); len(hits) != 1 || hits[0] != "星球" {
			t.Fatalf("%s: hit span %v", c.q, hits)
		}
	}
}
