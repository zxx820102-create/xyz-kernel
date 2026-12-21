package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

// buildMCPClientConfig generates a ready-to-paste MCP server config snippet for
// Claude Desktop, Cursor, Windsurf, or any MCP-compatible AI client so ordinary
// users never have to hand-write JSON or terminal flags.
func buildMCPClientConfig(exePath, vaultDir string) map[string]any {
	// Match prepareStartPaths. Omitting both flags would silently open the
	// default vault if the key for this Studio directory were missing.
	parent := filepath.Dir(filepath.Clean(vaultDir))
	args := []string{"mcp", "--key", filepath.Join(parent, "owner.key"), "--dir", vaultDir}
	if cosmos := discoverDefaultCosmos(vaultDir); cosmos != "" {
		args = append(args, "--cosmos", cosmos)
	}
	auditPath := filepath.Join(parent, "mcp_audit.jsonl")
	return map[string]any{
		"mcpServers": map[string]any{
			"xyz-memory": map[string]any{
				"command": exePath,
				"args":    args,
				"env": map[string]string{
					"XYZ_MCP_AUDIT_LOG": auditPath,
				},
			},
		},
	}
}

// resolvedExecutable follows the xyz short-name link, so MCP configs name the
// real xyz-memory file by absolute path, never a name another program may take.
func resolvedExecutable(executable func() (string, error)) func() (string, error) {
	return func() (string, error) {
		exe, err := executable()
		if err != nil {
			return "", err
		}
		if fi, err := os.Lstat(exe); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return exe, nil
		}
		return filepath.EvalSymlinks(exe)
	}
}

type mcpClientGuide struct {
	Client string   `json:"client"`
	Where  string   `json:"where"`
	Steps  []string `json:"steps"`
}

// buildMCPConnectGuide wraps the exact MCP server config with plain-language
// setup steps for major AI tools so ordinary people can connect their sovereign
// memory without editing JSON blind.
func buildMCPConnectGuide(exePath, vaultDir string) map[string]any {
	return map[string]any{
		"config":          buildMCPClientConfig(exePath, vaultDir),
		"privacy_promise": "你的原始加密记忆库始终留在你本机；只有当你主动向某个 AI 提问检索时，才会按权限返回相关片段，且每次读取都会写进本机审计日志。",
		"clients": []mcpClientGuide{
			{
				Client: "Claude Desktop",
				Where:  "设置 → 开发者（Developer）→ 编辑配置（Edit Config）",
				Steps:  []string{"点击复制上面的配置 JSON", "粘贴进 claude_desktop_config.json 并保存", "重启 Claude Desktop，直接问它“搜一下我的记忆”"},
			},
			{
				Client: "Cursor / Windsurf",
				Where:  "设置 → MCP Servers → Add new global MCP server",
				Steps:  []string{"点击复制上面的配置 JSON", "粘贴进 mcp.json 并保存", "在对话里直接让它搜索或记录你的本地记忆"},
			},
			{
				Client: "Codex / Antigravity / 其他 MCP 工具",
				Where:  "MCP 服务器配置页（STDIO 模式）",
				Steps:  []string{"直接使用 config.mcpServers.xyz-memory 里的 command 与 args", "保留 XYZ_MCP_AUDIT_LOG 环境变量以便本机留痕", "随时删掉这条配置即可完全断开连接"},
			},
		},
	}
}

func handleStudioMCPConfig(dir, token string, executable func() (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeStudioSecurityHeaders(w)
		if r.Method != http.MethodGet || !studioAuthed(r, token) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		exe, err := executable()
		if err != nil || !filepath.IsAbs(exe) {
			http.Error(w, "cannot locate the running Studio executable", http.StatusInternalServerError)
			return
		}
		var out any = buildMCPClientConfig(exe, dir)
		if r.URL.Query().Get("format") == "guide" {
			out = buildMCPConnectGuide(exe, dir)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
	}
}
