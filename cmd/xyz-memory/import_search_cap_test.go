package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// 搜索结果封顶 50 条时，要照实说命中多少、只显示多少；total 一直是库里总条数，不是命中数。
func TestStudioSearchSaysHitsWhenCapped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{6}
	var rows []record
	for i := 0; i < 60; i++ {
		rows = append(rows, makeRecord("chatgpt", zeroSHA, fmt.Sprint("hit-", i), "user", fmt.Sprintf("猫咪航空箱第%d问", i)))
	}
	for i := 0; i < 60; i++ {
		rows = append(rows, makeRecord("chatgpt", zeroSHA, fmt.Sprint("other-", i), "user", fmt.Sprintf("完全无关的闲聊%d", i)))
	}
	for i := 0; i < 3; i++ {
		rows = append(rows, makeRecord("chatgpt", zeroSHA, fmt.Sprint("rare-", i), "user", fmt.Sprintf("蓝鲸标本%d", i)))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, maxRecords); err != nil {
		t.Fatal(err)
	}
	h := newStudioHandler(dir, key, "tok-cap-1234567890")
	ck := studioLogin(t, h, "tok-cap-1234567890")
	get := func(q string) vaultSearchResult {
		req := studioTestRequest(http.MethodGet, "/api/search?q="+q, nil)
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var res vaultSearchResult
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil {
			t.Fatalf("search %q: %d %s", q, rec.Code, rec.Body.String())
		}
		return res
	}
	if r := get("猫咪航空箱"); len(r.Matches) != 50 || r.Matched != 60 || r.Total != 123 {
		t.Fatalf("capped search: shown=%d matched=%d total=%d, want 50/60/123", len(r.Matches), r.Matched, r.Total)
	}
	if r := get("蓝鲸标本"); r.Matched != 3 || len(r.Matches) != 3 || r.Total != 123 {
		t.Fatalf("small search: shown=%d matched=%d total=%d", len(r.Matches), r.Matched, r.Total)
	}
	for _, want := range []string{"只显示前"} {
		if !strings.Contains(studioScript, want) {
			t.Errorf("the capped-search note must say %q", want)
		}
	}
	if !strings.Contains(studioScript, "showing only the first") {
		t.Error("the English capped-search note must say it shows only the first n")
	}
}
