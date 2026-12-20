package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStudioCapabilitiesRequireAuth(t *testing.T) {
	const token = "test-token"
	const path = "/api/capabilities"
	h := newStudioHandler(t.TempDir(), [32]byte{}, token)
	request := func(method, path, header string) *httptest.ResponseRecorder {
		req := studioTestRequest(method, path, nil)
		if header != "" {
			req.Header.Set("X-XYZ-Memory-Token", header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, header := range []string{"", "wrong-token"} {
		if rec := request(http.MethodGet, path, header); rec.Code != http.StatusUnauthorized {
			t.Errorf("missing or invalid token: got %d, want 401", rec.Code)
		}
	}
	for _, header := range []string{"", token} {
		if rec := request(http.MethodGet, "/.well-known/agent-card.json", header); rec.Code != http.StatusNotFound {
			t.Errorf("retired endpoint: got %d, want 404", rec.Code)
		}
	}
	rec := request(http.MethodGet, path, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var card localCapabilityDescriptor
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatalf("decode capability card: %v", err)
	}
	if card.Name != "xyz-memory-dual-ark" || !card.Capabilities.VaultStoredLocally || !card.Capabilities.AIReadsSentToAIService {
		t.Fatalf("unexpected capability card: %+v", card)
	}
	if len(card.Protocols) != 1 || card.Protocols[0] != "mcp-stdio" {
		t.Fatalf("expected only mcp-stdio protocol, got %v", card.Protocols)
	}

	req := studioTestRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: studioCookieName, Value: token})
	viaCookie := httptest.NewRecorder()
	h.ServeHTTP(viaCookie, req)
	if viaCookie.Code != http.StatusOK || viaCookie.Body.String() != rec.Body.String() {
		t.Fatal("Studio cookie should return the same capability card")
	}
	badRec := request(http.MethodPost, path, token)
	if badRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST, got %d", badRec.Code)
	}
}
