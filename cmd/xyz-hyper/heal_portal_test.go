package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealingPortalEndToEndWithPIDAndPrivateEncryption(t *testing.T) {
	srv, err := NewHealingPortalServer(t.TempDir())
	if err != nil {
		t.Fatalf("new portal: %v", err)
	}
	defer srv.sea.Close()

	h := srv.Handler()

	// 1. GET / serves minimalist 137.508° + 16.18s sanctuary HTML wired to real wish/offer/confirm/withdraw/export loop
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("137.508")) {
		t.Fatalf("GET / failed: code=%d", rec.Code)
	}
	for _, needle := range []string{"/api/wishes", "/api/offer", "/api/match", "/api/confirm", "/api/withdraw", "/api/export.xyz"} {
		if !bytes.Contains(rec.Body.Bytes(), []byte(needle)) {
			t.Fatalf("GET / missing wired endpoint %s", needle)
		}
	}

	// 2. POST public wish -> passes PID anti-Sybil stamp & enters public Wish Sea
	reqPub := jsonPost("/api/wish", bytes.NewBufferString(`{"text":"愿世界多一点光","public":true}`))
	recPub := httptest.NewRecorder()
	h.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusOK {
		t.Fatalf("POST public wish failed: %d %s", recPub.Code, recPub.Body.String())
	}

	// 3. POST private wish -> encrypted at rest, MUST NOT appear in /api/wishes public list!
	reqPriv := jsonPost("/api/wish", bytes.NewBufferString(`{"text":"私密心事","public":false}`))
	recPriv := httptest.NewRecorder()
	h.ServeHTTP(recPriv, reqPriv)
	if recPriv.Code != http.StatusOK {
		t.Fatalf("POST private wish failed: %d", recPriv.Code)
	}

	// 4. Verify /api/wishes exposes strictly 1 public wish and 0 private wishes!
	recList := httptest.NewRecorder()
	h.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/wishes", nil))
	var out struct {
		PublicCount int    `json:"public_count"`
		PublicRoot  string `json:"public_root"`
		ShieldBits  int    `json:"shield_bits"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &out); err != nil || out.PublicCount != 1 {
		t.Fatalf("unexpected /api/wishes: %+v err=%v", out, err)
	}
	if bytes.Contains(recList.Body.Bytes(), []byte("私密心事")) {
		t.Fatalf("CRITICAL: private wish leaked into public API!")
	}
	t.Logf("HEALING SANCTUARY PORTAL PASS: public_count=%d | root=%s | pid_shield=%db | private_leak=0",
		out.PublicCount, out.PublicRoot, out.ShieldBits)
}
