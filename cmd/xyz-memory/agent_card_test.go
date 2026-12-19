package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalCapabilityCardWellKnownEndpoint(t *testing.T) {
	dir := t.TempDir()
	h := handleWellKnownAgentCard(dir)

	req := httptest.NewRequest(http.MethodGet, "/.well-known/agent-card.json", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var card localCapabilityDescriptor
	if err := json.Unmarshal(rec.Body.Bytes(), &card); err != nil {
		t.Fatalf("decode capability card: %v", err)
	}
	if card.Name != "xyz-memory-dual-ark" || !card.Capabilities.ZeroCloudUpload || !card.Capabilities.LocalOnly {
		t.Fatalf("unexpected capability card: %+v", card)
	}
	if len(card.Protocols) != 1 || card.Protocols[0] != "mcp-stdio" {
		t.Fatalf("expected only mcp-stdio protocol, got %v", card.Protocols)
	}

	// POST must be rejected (read-only discovery).
	badReq := httptest.NewRequest(http.MethodPost, "/.well-known/agent-card.json", nil)
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on POST, got %d", badRec.Code)
	}
}
