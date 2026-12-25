package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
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
	auditPath := studioAuditLog(vaultDir)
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

// mcpGuidePrivacyNote says only what the product actually does: the memory
// files stay on this computer; xyz_memory_search hands every returned entry to
// the AI client and from there to the AI service it uses (cmd/xyz-memory/mcp.go
// tools/list description), at most mcpSearchMaxPerCall (10) entries per call
// and mcpSessionMaxDistinct (100) distinct entries per connection
// (mcp_limits.go); the local audit log records only tool name, UTC time and ok
// status, never queries or vault text (mcp_audit.go), and audit write errors do
// not abort MCP responses (recordMCPAuditEvent ignores the append error).
const mcpGuidePrivacyNote = "记忆库文件留在这台电脑上。AI 调用搜索时，搜到的条目（每次最多 10 条，一个连接最多 100 条不同条目）会交给这个 AI 工具，再传到它用的 AI 服务；已经传出去的，删掉配置也收不回。本机审计只记调用了哪个工具、什么时间、成没成，不记内容；审计文件写不进时不会拦下这次读取。"

// codexGuideForConfig derives a ready-to-run `codex mcp add` command and a
// [mcp_servers.xyz-memory] TOML table from the same mcpServers config handed to
// the other clients, so Codex users never have to translate JSON to TOML by
// hand (Codex reads ~/.codex/config.toml, not JSON).
func codexGuideForConfig(server map[string]any) map[string]any {
	command, _ := server["command"].(string)
	args, _ := server["args"].([]string)
	env, _ := server["env"].(map[string]string)

	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var toml strings.Builder
	toml.WriteString("[mcp_servers.xyz-memory]\n")
	toml.WriteString("command = " + tomlString(command) + "\n")
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = tomlString(a)
	}
	toml.WriteString("args = [" + strings.Join(quoted, ", ") + "]\n")
	if len(keys) > 0 {
		toml.WriteString("\n[mcp_servers.xyz-memory.env]\n")
		for _, k := range keys {
			toml.WriteString(k + " = " + tomlString(env[k]) + "\n")
		}
	}
	return map[string]any{
		"add_command": addCommand("codex mcp add xyz-memory", "--env", server),
		"config_toml": strings.TrimRight(toml.String(), "\n"),
	}
}

// thenRun separates two commands pasted together. cmd.exe knows no ";", and
// PowerShell no "&"; both run one line after the other.
func thenRun(goos string) string {
	if goos == "windows" {
		return "\n"
	}
	return "; "
}

// addCommand is the one line that hands the same server to a client with an
// "mcp add" command of its own: the client's words, the environment, then the
// program and its arguments after "--".
func addCommand(client, envFlag string, server map[string]any) string {
	command, _ := server["command"].(string)
	args, _ := server["args"].([]string)
	env, _ := server["env"].(map[string]string)
	line := []string{client}
	for _, k := range slices.Sorted(maps.Keys(env)) {
		line = append(line, envFlag, codexAddArg(k+"="+env[k]))
	}
	line = append(line, "--", codexAddArg(command))
	for _, a := range args {
		line = append(line, codexAddArg(a))
	}
	return strings.Join(line, " ")
}

// codexAddArg quotes one token of a generated "mcp add" line. Plain
// tokens such as "mcp" or "--key" stay bare; paths and anything with spaces or
// punctuation get POSIX single quotes, or double quotes on Windows because
// cmd.exe does not treat single quotes as quoting.
func codexAddArg(s string) string {
	plain := s != ""
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	if runtime.GOOS == "windows" {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return shellQuote(s)
}

// tomlString encodes a Go string as a TOML basic string; JSON string escaping
// (\", \\, \n, \t, \uXXXX) is valid inside TOML basic strings.
func tomlString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// buildMCPConnectGuide wraps the exact MCP server config with plain-language
// setup steps for major AI tools so ordinary people can connect their local
// memory without editing JSON blind.
func buildMCPConnectGuide(exePath, vaultDir string) map[string]any {
	cfg := buildMCPClientConfig(exePath, vaultDir)
	servers, _ := cfg["mcpServers"].(map[string]any)
	server, _ := servers["xyz-memory"].(map[string]any)

	const (
		copyConfig = "复制 config 里的内容"
		mergeKeep  = `；文件里已经有 mcpServers 的话，只把 "xyz-memory": {…} 这一段加进去，别的不动，改前先复制一份旧文件`
		searchOnly = "在对话里直接让它搜索你的本地记忆"
	)
	return map[string]any{
		"config":       cfg,
		"privacy_note": mcpGuidePrivacyNote,
		"codex":        codexGuideForConfig(server),
		// --scope user: every project on this computer, not only the current folder.
		// An entry of an older version keeps its name and its old program, and "add"
		// refuses to replace it: take it away first (nothing there is only a message).
		"claude_code": map[string]any{"add_command": "claude mcp remove xyz-memory --scope user" + thenRun(runtime.GOOS) + addCommand("claude mcp add xyz-memory --scope user", "--env", server)},
		"clients": []mcpClientGuide{
			{
				Client: "Claude Code",
				Where:  "你自己的终端（不用改任何文件）",
				Steps: []string{
					"把 claude_code.add_command 里的整条命令（claude mcp add xyz-memory …）粘贴到终端，按回车",
					"新开一个 Claude Code 窗口；想确认接上了，运行 claude mcp list",
					"直接问它“搜一下我的记忆”",
				},
			},
			{
				Client: "Claude Desktop",
				Where:  "设置 → 开发者（Developer）→ 编辑配置（Edit Config）",
				Steps: []string{
					copyConfig,
					"粘贴进 claude_desktop_config.json 并保存" + mergeKeep,
					"重启 Claude Desktop，直接问它“搜一下我的记忆”",
				},
			},
			{
				Client: "Cursor",
				Where:  "mcp.json（Cursor 的 Customize 页里打开 MCP 配置；入口名以你当前版本为准）",
				Steps: []string{
					copyConfig,
					"粘贴进 mcp.json 并保存" + mergeKeep,
					searchOnly,
				},
			},
			{
				Client: "Windsurf",
				Where:  "mcp_config.json（Cascade 的 MCP 菜单 → Open MCP config file；macOS/Linux 是 ~/.config/devin/mcp_config.json，Windows 是 %AppData%/devin/mcp_config.json）",
				Steps: []string{
					copyConfig,
					"粘贴进 mcp_config.json 并保存" + mergeKeep,
					searchOnly,
				},
			},
			{
				Client: "Antigravity",
				Where:  "mcp_config.json（App: Plugins > Installed > MCP Servers → Copy Config File Path 打开 ~/.gemini/config/mcp_config.json；IDE: agent 侧边栏的 … → MCP Servers）",
				Steps: []string{
					copyConfig,
					"粘贴进 mcp_config.json 并保存（mcpServers 下的 command/args/env 和 config 一样）" + mergeKeep,
					searchOnly,
				},
			},
			{
				Client: "Codex",
				Where:  "~/.codex/config.toml 的 [mcp_servers.xyz-memory] 表（Codex 不收 JSON）",
				Steps: []string{
					"在终端运行 codex.add_command 里的整条命令（codex mcp add xyz-memory …），或者把 codex.config_toml 的内容加进 ~/.codex/config.toml",
					"文件里已经有 [mcp_servers.*] 的话，只加 [mcp_servers.xyz-memory] 这一段，别的不动，改前先复制一份旧文件",
					"重启 Codex 后，在对话里直接让它搜索你的本地记忆",
				},
			},
		},
	}
}

// connectFromTemp is candidate wording (候选措辞).
const connectFromTemp = "这个程序现在在一个临时位置运行，接上了明天也会断，所以先不给配置。请把程序挪到固定的文件夹（macOS：拖进「应用程序」），从那里打开，再来接。接好以后，程序别再挪动。\nThis program is running from a temporary place, so a connection made now would break tomorrow. Move it to a folder of its own (macOS: drag it into Applications), open it from there and connect then. Do not move it afterwards."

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
		if temporaryProgram(exe) {
			http.Error(w, connectFromTemp, http.StatusConflict)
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
