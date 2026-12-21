package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestHandleStudioMCPConfigGuideModeAndBackwardCompat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	fakeExe := filepath.Join(t.TempDir(), "xyz-memory")
	tok := "mcp-guide-tok"
	h := handleStudioMCPConfig(dir, tok, func() (string, error) { return fakeExe, nil })

	// 1. Default mode remains pure mcpServers JSON (backward compatible).
	reqDefault := httptest.NewRequest(http.MethodGet, "/api/mcp-config", nil)
	reqDefault.Header.Set("X-XYZ-Memory-Token", tok)
	recDefault := httptest.NewRecorder()
	h.ServeHTTP(recDefault, reqDefault)
	if recDefault.Code != http.StatusOK {
		t.Fatalf("default mode status=%d", recDefault.Code)
	}
	var rawCfg map[string]any
	if err := json.Unmarshal(recDefault.Body.Bytes(), &rawCfg); err != nil {
		t.Fatalf("decode default json: %v", err)
	}
	if _, ok := rawCfg["mcpServers"]; !ok {
		t.Fatalf("default mode missing mcpServers key: %v", rawCfg)
	}

	// 2. Guide mode (?format=guide) includes config + plain-language client steps.
	reqGuide := httptest.NewRequest(http.MethodGet, "/api/mcp-config?format=guide", nil)
	reqGuide.Header.Set("X-XYZ-Memory-Token", tok)
	recGuide := httptest.NewRecorder()
	h.ServeHTTP(recGuide, reqGuide)
	if recGuide.Code != http.StatusOK {
		t.Fatalf("guide mode status=%d", recGuide.Code)
	}
	var guide struct {
		Config         map[string]any   `json:"config"`
		PrivacyPromise string           `json:"privacy_promise"`
		Clients        []mcpClientGuide `json:"clients"`
	}
	if err := json.Unmarshal(recGuide.Body.Bytes(), &guide); err != nil {
		t.Fatalf("decode guide json: %v", err)
	}
	if _, ok := guide.Config["mcpServers"]; !ok || guide.PrivacyPromise == "" || len(guide.Clients) < 3 {
		t.Fatalf("unexpected guide payload: %+v", guide)
	}
}
