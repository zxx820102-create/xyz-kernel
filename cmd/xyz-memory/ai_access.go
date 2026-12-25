package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// aiPauseFile, while it is there, makes every MCP call for this vault come back
// empty-handed, also in AI programs that are already running. The program
// checks it; the AI is not merely asked. A program that can change files on
// this computer could still remove it or open the vault by itself.
const aiPauseFile = ".xyz-ai-paused"

// Candidate wording (候选措辞).
const mcpPausedText = "The person has paused AI access to this memory. Nothing was read and nothing was handed over. Do not try again; they can turn it back on in " + mcpStudio + "."

func aiPaused(vault string) bool {
	_, err := os.Lstat(filepath.Join(vault, aiPauseFile))
	return err == nil
}

func setAIPaused(vault string, paused bool) error {
	path := filepath.Join(vault, aiPauseFile)
	if paused {
		return writePrivateBytes(path, []byte("paused\n"))
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// aiAccessView is what the log next to the vault can tell: how often, never what.
type aiAccessView struct {
	Paused   bool   `json:"paused"`
	Today    int    `json:"today"`          // searches that returned something to an AI
	Last     string `json:"last,omitempty"` // the last call of any kind, UTC
	Unusable bool   `json:"unusable,omitempty"`
}

// studioAuditLog is where the MCP config Studio hands out writes its log.
func studioAuditLog(vault string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(vault)), "mcp_audit.jsonl")
}

func aiAccess(vault string, now time.Time) aiAccessView {
	v := aiAccessView{Paused: aiPaused(vault)}
	raw, err := os.ReadFile(studioAuditLog(vault))
	if err != nil {
		v.Unusable = !os.IsNotExist(err)
		return v
	}
	if _, _, err := verifyMCPAuditBytes(raw); err != nil {
		v.Unusable = true
		return v
	}
	day := now.In(searchLoc).Format(time.DateOnly)
	for line := range bytes.Lines(raw) {
		var e mcpAuditEntry
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		v.Last = e.TSUTC
		t, err := time.Parse(time.RFC3339Nano, e.TSUTC)
		if err == nil && e.OK && strings.HasSuffix(e.Tool, "_search") && t.In(searchLoc).Format(time.DateOnly) == day {
			v.Today++
		}
	}
	return v
}

func handleStudioAIAccess(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
				return
			}
			var req struct {
				Paused *bool `json:"paused"`
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req) != nil || req.Paused == nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if err := setAIPaused(dir, *req.Paused); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		} else if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		writeStudioJSON(w, aiAccess(dir, time.Now()))
	}
}
