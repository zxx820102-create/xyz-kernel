package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWarmHealthzAndSanctuary(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatalf("newWarmHumanAppHandler: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("/healthz json: %v", err)
	}
	if body["status"] != "ok" || body["sanctuary"] != "/sanctuary" {
		t.Fatalf("/healthz body = %+v", body)
	}

	sReq := httptest.NewRequest(http.MethodGet, "/sanctuary", nil)
	sRec := httptest.NewRecorder()
	h.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK {
		t.Fatalf("/sanctuary status = %d, want 200", sRec.Code)
	}
	if !strings.Contains(sRec.Body.String(), "极简许愿静室") || !strings.Contains(sRec.Body.String(), "/api/wish") || !strings.Contains(sRec.Body.String(), "warm-owner:") || !strings.Contains(sRec.Body.String(), "X-Warm-Self") {
		t.Fatalf("/sanctuary html missing expected sanctuary or owner-token markers")
	}
}
