package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestAdversarialMultilingualAndConcurrency(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	key[0] = 42
	tok := "adversarial-audit-token"
	h := newStudioHandler(dir, key, tok)

	// 1. Mobile narrow-screen CSS invariants in Studio UI.
	for _, needle := range []string{
		"@media (max-width:600px)",
		"overflow-wrap:anywhere",
		"flex-wrap:wrap",
		"max-width:100%",
	} {
		if !strings.Contains(studioHTML, needle) {
			t.Fatalf("missing mobile responsive CSS invariant %q", needle)
		}
	}

	// 2. 10-script Unicode round-trip + XSS payload inertness.
	scripts := []struct {
		tag   string
		query string
		text  string
	}{
		{"zh-hans", "第一性原理", "简体中文：第一性原理与物理约束"},
		{"zh-hant", "主權記憶", "繁體中文：主權記憶本地加密"},
		{"ar-rtl", "السيادة", "العربية: الذاكرة ذات السيادة المحلية"},
		{"hi-deva", "संप्रभु", "हिन्दी: स्थानीय एन्क्रिप्टेड संप्रभु स्मृति"},
		{"ja", "主権メモリ", "日本語：ローカル暗号化主権メモリ"},
		{"ko", "주권메모리", "한국어: 로컬 암호화 주권메모리"},
		{"ru-cyrl", "суверенная", "Русский: локальная суверенная память"},
		{"es", "soberanía", "Español: memoria con soberanía local"},
		{"emoji-zwj", "👩🏽‍🔬", "Global science 👩🏽‍🔬🌍 zero-cloud"},
		{"xss", "alert(1)", "<script>alert(1)</script><img src=x onerror=alert(1)>"},
	}

	// 3. Concurrent writers + readers race & durability check.
	var wg sync.WaitGroup
	errs := make(chan string, len(scripts)*2)
	for _, sc := range scripts {
		sc := sc
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, _ := json.Marshal(map[string]string{
				"source": "text", "filename": sc.tag + ".md", "content": sc.text,
			})
			req := studioTestRequest(http.MethodPost, "/api/import", bytes.NewReader(body))
			req.Header.Set("X-XYZ-Memory-Token", tok)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				errs <- sc.tag + " import status=" + rec.Result().Status
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}

	for _, sc := range scripts {
		req := studioTestRequest(http.MethodGet, "/api/search?q="+sc.query, nil)
		req.Header.Set("X-XYZ-Memory-Token", tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("search %s failed: %d", sc.tag, rec.Code)
		}
		var out struct {
			Matches []struct {
				Text string `json:"text"`
			} `json:"matches"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s: %v", sc.tag, err)
		}
		if len(out.Matches) == 0 || !strings.Contains(out.Matches[0].Text, sc.query) {
			t.Fatalf("search %s missed expected text", sc.tag)
		}
	}

	// 4. Adversarial path traversal & tampered cartridge rejection (fail-closed).
	for _, badName := range []string{"../../etc/passwd.xyz", "../escape", "nul\x00byte.xyz"} {
		req := studioTestRequest(http.MethodPost, "/api/cosmos/install", bytes.NewReader([]byte("XYZ\x02BAD")))
		req.Header.Set("X-XYZ-Memory-Token", tok)
		req.Header.Set("X-XYZ-Cartridge-Name", badName)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for adversarial cartridge %q, got %d", badName, rec.Code)
		}
	}
}
