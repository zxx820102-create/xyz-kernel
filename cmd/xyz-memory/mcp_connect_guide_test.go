package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestHandleStudioMCPConfigGuideModeAndBackwardCompat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	fakeExe := testExe("my tools", "xyz-memory")
	tok := "mcp-guide-tok"
	h := handleStudioMCPConfig(dir, tok, func() (string, error) { return fakeExe, nil })
	auditPath := filepath.Join(filepath.Dir(dir), "mcp_audit.jsonl")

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

	// 2. Guide mode requires the same auth as default mode: no token or a wrong
	// token gets a 401 reply that is not JSON.
	for _, tc := range []struct{ name, token string }{
		{"no token", ""},
		{"wrong token", "not-the-studio-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/mcp-config?format=guide", nil)
			if tc.token != "" {
				req.Header.Set("X-XYZ-Memory-Token", tc.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("guide without valid token status=%d, want 401", rec.Code)
			}
			if json.Valid(rec.Body.Bytes()) {
				t.Fatalf("401 reply must not be JSON, got %q", rec.Body.String())
			}
		})
	}

	// 3. Authorized guide mode includes config + plain-language client steps.
	reqGuide := httptest.NewRequest(http.MethodGet, "/api/mcp-config?format=guide", nil)
	reqGuide.Header.Set("X-XYZ-Memory-Token", tok)
	recGuide := httptest.NewRecorder()
	h.ServeHTTP(recGuide, reqGuide)
	if recGuide.Code != http.StatusOK {
		t.Fatalf("guide mode status=%d", recGuide.Code)
	}
	var guide struct {
		Config      map[string]any `json:"config"`
		PrivacyNote string         `json:"privacy_note"`
		Codex       struct {
			AddCommand string `json:"add_command"`
			ConfigTOML string `json:"config_toml"`
		} `json:"codex"`
		ClaudeCode struct {
			AddCommand string `json:"add_command"`
		} `json:"claude_code"`
		Clients []mcpClientGuide `json:"clients"`
	}
	if err := json.Unmarshal(recGuide.Body.Bytes(), &guide); err != nil {
		t.Fatalf("decode guide json: %v", err)
	}
	if _, ok := guide.Config["mcpServers"]; !ok {
		t.Fatalf("guide missing config.mcpServers: %v", guide.Config)
	}
	var guideRaw map[string]any
	if err := json.Unmarshal(recGuide.Body.Bytes(), &guideRaw); err != nil {
		t.Fatalf("decode guide raw json: %v", err)
	}
	if _, ok := guideRaw["privacy_promise"]; ok {
		t.Fatalf("guide still exposes privacy_promise; it must be a privacy_note, not a promise")
	}

	// The guide config must be exactly the default-mode config: same vault, key
	// and XYZ_MCP_AUDIT_LOG env (not a neighbouring directory or a stripped copy).
	if !reflect.DeepEqual(guide.Config, rawCfg) {
		t.Fatalf("guide config = %v, want the default-mode config %v", guide.Config, rawCfg)
	}

	// The Studio token must never appear anywhere in the guide body.
	if strings.Contains(recGuide.Body.String(), tok) {
		t.Fatalf("guide response leaks the Studio token")
	}

	// Privacy wording must match what the product actually does: returned
	// entries go to the AI service, limits are 10 per call / 100 distinct per
	// connection, and the audit log does not block a read when it cannot be
	// written. It must not repeat the old false promises.
	if guide.PrivacyNote == "" {
		t.Fatalf("guide missing privacy_note")
	}
	for _, want := range []string{"AI 服务", "每次最多 10 条", "100 条不同条目", "审计", "不记内容", "写不进时不会拦"} {
		if !strings.Contains(guide.PrivacyNote, want) {
			t.Errorf("privacy_note missing %q: %q", want, guide.PrivacyNote)
		}
	}
	for _, banned := range []string{"始终", "每次读取都会", "按权限", "只有当你主动"} {
		if strings.Contains(guide.PrivacyNote, banned) {
			t.Errorf("privacy_note still claims %q: %q", banned, guide.PrivacyNote)
		}
	}

	// There is no write/record tool in the product: only search is offered.
	if strings.Contains(recGuide.Body.String(), "或记录") || strings.Contains(recGuide.Body.String(), "记录你的本地记忆") {
		t.Fatalf("guide claims a record/write tool that does not exist (tools/list only has stats + search)")
	}

	// Each client must name its own real config file / command (and no other).
	wantClientFiles := []struct {
		client string
		wants  []string
	}{
		{"Claude Code", []string{"claude mcp add xyz-memory", "claude mcp list"}},
		{"Claude Desktop", []string{"claude_desktop_config.json"}},
		{"Cursor", []string{"mcp.json"}},
		{"Windsurf", []string{"mcp_config.json", "~/.config/devin/mcp_config.json"}},
		{"Antigravity", []string{"mcp_config.json", "~/.gemini/config/mcp_config.json"}},
		{"Codex", []string{"config.toml", "codex mcp add"}},
	}
	if len(guide.Clients) != len(wantClientFiles) {
		t.Fatalf("guide has %d clients, want %d: %+v", len(guide.Clients), len(wantClientFiles), guide.Clients)
	}
	byName := map[string]mcpClientGuide{}
	for _, c := range guide.Clients {
		byName[c.Client] = c
	}
	for _, want := range wantClientFiles {
		c, ok := byName[want.client]
		if !ok {
			t.Errorf("guide missing client %q", want.client)
			continue
		}
		text := c.Where + "\n" + strings.Join(c.Steps, "\n")
		for _, sub := range want.wants {
			if !strings.Contains(text, sub) {
				t.Errorf("client %s missing %q in: %s", want.client, sub, text)
			}
		}
	}

	// Codex does not accept JSON: the guide must carry a generated codex mcp add
	// command and TOML table derived from the same config.
	codexText := byName["Codex"].Where + "\n" + strings.Join(byName["Codex"].Steps, "\n")
	if strings.Contains(codexText, "配置页") {
		t.Errorf("Codex has no MCP config page; got: %s", codexText)
	}
	if !strings.Contains(guide.Codex.AddCommand, "codex mcp add xyz-memory") ||
		!strings.Contains(guide.Codex.AddCommand, "XYZ_MCP_AUDIT_LOG="+auditPath) ||
		!strings.Contains(guide.Codex.AddCommand, fakeExe) {
		t.Errorf("codex.add_command incomplete: %q", guide.Codex.AddCommand)
	}
	if !strings.Contains(guide.Codex.ConfigTOML, "[mcp_servers.xyz-memory]") ||
		!strings.Contains(guide.Codex.ConfigTOML, "XYZ_MCP_AUDIT_LOG = "+tomlString(auditPath)) ||
		!strings.Contains(guide.Codex.ConfigTOML, "command = "+tomlString(fakeExe)) {
		t.Errorf("codex.config_toml incomplete: %q", guide.Codex.ConfigTOML)
	}

	// Claude Code gets one line for every project of this person, naming this
	// program and this vault, with the visit log on.
	if got := guide.ClaudeCode.AddCommand; !strings.HasPrefix(got, "claude mcp remove xyz-memory --scope user"+thenRun(runtime.GOOS)+"claude mcp add xyz-memory --scope user --env ") ||
		!strings.Contains(got, "XYZ_MCP_AUDIT_LOG="+auditPath) || !strings.Contains(got, " -- "+codexAddArg(fakeExe)+" mcp --key ") {
		t.Errorf("claude_code.add_command incomplete: %q", got)
	}

	// 4. Any other format value keeps the default JSON config.
	reqOther := httptest.NewRequest(http.MethodGet, "/api/mcp-config?format=xxx", nil)
	reqOther.Header.Set("X-XYZ-Memory-Token", tok)
	recOther := httptest.NewRecorder()
	h.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("other format status=%d", recOther.Code)
	}
	var otherCfg map[string]any
	if err := json.Unmarshal(recOther.Body.Bytes(), &otherCfg); err != nil {
		t.Fatalf("decode other format json: %v", err)
	}
	if !reflect.DeepEqual(otherCfg, rawCfg) {
		t.Fatalf("?format=xxx = %v, want the default-mode config %v", otherCfg, rawCfg)
	}
	if _, ok := otherCfg["privacy_note"]; ok {
		t.Fatalf("?format=xxx must not return the guide payload")
	}
}

// The expected text is written by hand, not built with tomlString or codexAddArg,
// so a dropped --key/--dir, a lost quote or a wrong server name turns this red.
func TestCodexGuideTextAndMergeAdvice(t *testing.T) {
	got := codexGuideForConfig(map[string]any{
		"command": "/A B/xyz-memory",
		"args":    []string{"mcp", "--key", "/it's/owner.key", "--dir", "/it's/vault"},
		"env":     map[string]string{"XYZ_MCP_AUDIT_LOG": `C:\a "b"`},
	})
	add := `codex mcp add xyz-memory --env 'XYZ_MCP_AUDIT_LOG=C:\a "b"' -- '/A B/xyz-memory' mcp --key '/it'\''s/owner.key' --dir '/it'\''s/vault'`
	if runtime.GOOS == "windows" {
		add = `codex mcp add xyz-memory --env "XYZ_MCP_AUDIT_LOG=C:\a ""b""" -- "/A B/xyz-memory" mcp --key "/it's/owner.key" --dir "/it's/vault"`
	}
	toml := `[mcp_servers.xyz-memory]
command = "/A B/xyz-memory"
args = ["mcp", "--key", "/it's/owner.key", "--dir", "/it's/vault"]

[mcp_servers.xyz-memory.env]
XYZ_MCP_AUDIT_LOG = "C:\\a \"b\""`
	if got["add_command"] != add || got["config_toml"] != toml {
		t.Errorf("codex text:\n%s\n%s\nwant:\n%s\n%s", got["add_command"], got["config_toml"], add, toml)
	}
	for _, c := range buildMCPConnectGuide("/x", t.TempDir())["clients"].([]mcpClientGuide) {
		if c.Client == "Claude Code" {
			continue // one command, no file to edit
		}
		steps, only := strings.Join(c.Steps, "\n"), `只把 "xyz-memory"`
		if c.Client == "Codex" {
			only = "只加 [mcp_servers.xyz-memory]"
		}
		if !strings.Contains(steps, only) || !strings.Contains(steps, "改前先复制一份旧文件") || strings.Contains(steps, "点击复制") {
			t.Errorf("%s: steps must say to add only this entry and keep a copy first: %s", c.Client, steps)
		}
		if (c.Client == "Windsurf" || c.Client == "Antigravity") && strings.Contains(steps, " mcp.json") {
			t.Errorf("%s reads mcp_config.json, not mcp.json: %s", c.Client, steps)
		}
	}
}
