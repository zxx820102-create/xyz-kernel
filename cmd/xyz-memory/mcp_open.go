package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const mcpOpenTool = "xyz_memory_open"

// Candidate wording (候选措辞).
const (
	mcpOpenDescription = "Open the person's memory room (Studio) in the browser on their own computer, where they read, add, back up, and press Keep or No on sentences you handed over. Use it when they ask, or when a sentence waits and they do not know where to find it. It gives you nothing to read."
	mcpOpenedText      = "The memory room is opening in the browser on the person's computer. Sentences you handed over wait at the top of that page."
	mcpOpenAgainText   = "It was opened a moment ago; look for the browser window. Nothing was opened again."
	mcpOpenFailText    = "The memory room could not be opened from here. The person can open " + mcpStudio + "."
)

// mcpOpenEvery keeps a program from filling the screen with windows.
const mcpOpenEvery = 30 * time.Second

func mcpOpenDefinition() map[string]any {
	return map[string]any{
		"name": mcpOpenTool, "description": mcpOpenDescription, "annotations": mcpHandsOver,
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
	}
}

// openRoomFn is replaced in tests.
var openRoomFn = openRoom

// openRoom starts this same program as the person would. It outlives the AI
// program, and in launch mode it prints no link, so the AI never sees the token.
func openRoom(vaultDir string) error {
	exe, err := resolvedExecutable(os.Executable)()
	if err != nil {
		return err
	}
	args := []string{"start"}
	if !mcpDefaultVault(vaultDir) {
		args = []string{"studio", "--key", filepath.Join(filepath.Dir(vaultDir), "owner.key"), "--dir", vaultDir}
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), launcherEnv+"=1")
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func handleMCPOpen(sess *mcpSession, dir string, id any, now time.Time) mcpResponse {
	text := mcpOpenedText
	switch {
	case !sess.opened.IsZero() && now.Sub(sess.opened) < mcpOpenEvery:
		text = mcpOpenAgainText
	case openRoomFn(dir) != nil:
		return mcpToolRefusal(id, mcpOpenFailText)
	default:
		sess.opened = now
	}
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}}
}
