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
		cfg := buildMCPClientConfig(exe, dir)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(cfg)
	}
}
