package main

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Pausing stops an AI program that is already connected, for reading and for
// handing over, until the person turns it back on.
func TestPauseStopsAnAIThatIsAlreadyConnected(t *testing.T) {
	dir, key, _ := proposalRoom(t)
	sess := newMCPSession()
	ask := func() string {
		resp := handleMCPToolCall(sess, dir, key, "", 1, []byte(`{"name":"xyz_memory_search","arguments":{"query":"国庆 云南"}}`))
		return resp.Result.(map[string]any)["content"].([]map[string]string)[0]["text"]
	}
	if out := ask(); !strings.Contains(out, "想去云南") {
		t.Fatal(out)
	}
	h := newStudioHandler(dir, key, iconTok)
	if rec := iconRequest(h, http.MethodPost, "/api/ai-access", `{"paused":true}`, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"paused":true`) {
		t.Fatal(rec.Code, rec.Body)
	}
	if out := ask(); out != mcpPausedText {
		t.Fatalf("still reads: %s", out)
	}
	if text, refused := propose(t, sess, dir, key, "妈妈对青霉素过敏"); !refused || text != mcpPausedText {
		t.Fatalf("still hands over: %s", text)
	}
	// The person's own page goes on working.
	if rec := iconRequest(h, http.MethodGet, "/api/search?q=%E4%BA%91%E5%8D%97", "", nil); !strings.Contains(rec.Body.String(), "想去云南") {
		t.Fatal("Studio search stopped too")
	}
	for name, edit := range map[string]func(*http.Request){
		"no token":   func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") },
		"other page": func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:9999") },
	} {
		if rec := iconRequest(h, http.MethodPost, "/api/ai-access", `{"paused":false}`, edit); rec.Code == 200 || !aiPaused(dir) {
			t.Errorf("%s turned it back on", name)
		}
	}
	if rec := iconRequest(h, http.MethodGet, "/api/ai-access", "", func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }); rec.Code != 401 {
		t.Errorf("the visit record needs the token: %d", rec.Code)
	}
	if rec := iconRequest(h, http.MethodPost, "/api/ai-access", `{}`, nil); rec.Code != 400 || !aiPaused(dir) {
		t.Errorf("an empty request changed something: %d", rec.Code)
	}
	iconRequest(h, http.MethodPost, "/api/ai-access", `{"paused":false}`, nil)
	if out := ask(); !strings.Contains(out, "想去云南") {
		t.Fatalf("not turned back on: %s", out)
	}
}

func TestAIAccessCountsTodaysSearches(t *testing.T) {
	dir, _, _ := proposalRoom(t)
	if v := aiAccess(dir, time.Now()); v != (aiAccessView{}) {
		t.Fatalf("no log yet: %+v", v)
	}
	log := studioAuditLog(dir)
	for _, e := range []struct {
		tool string
		ok   bool
	}{{"xyz_memory_search", true}, {"xyz_memory_search", false}, {"xyz_memory_stats", true}, {"xyz_memory_search", true}, {mcpProposeTool, true}} {
		if err := appendMCPAuditEntry(log, e.tool, e.ok); err != nil {
			t.Fatal(err)
		}
	}
	if v := aiAccess(dir, time.Now()); v.Today != 2 || v.Last == "" || v.Unusable {
		t.Errorf("today: %+v, want 2 searches", v)
	}
	if v := aiAccess(dir, time.Now().AddDate(0, 0, 1)); v.Today != 0 || v.Last == "" {
		t.Errorf("tomorrow: %+v, want 0 with the last visit kept", v)
	}
	raw, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(raw), mcpProposeTool) {
		t.Errorf("handing over must be on the log: %v", err)
	}
	if err := os.WriteFile(log, []byte(strings.Replace(string(raw), `"ok":false`, `"ok":true`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := aiAccess(dir, time.Now()); !v.Unusable || v.Today != 0 {
		t.Errorf("a changed log must not be counted: %+v", v)
	}
}
