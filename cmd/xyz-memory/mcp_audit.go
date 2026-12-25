package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const mcpAuditGenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

var mcpAuditMu sync.Mutex

// mcpAuditEntry is a local, unanchored hash-chained tamper-evident log record.
// Limitations: stored as a local file rewritten atomically on append (under a
// cross-process lock, see lockMCPAudit), carries no
// external timestamp/anchor (so an attacker with filesystem write access can
// replace the entire file), and write errors do not abort MCP responses.
// Privacy: records ONLY allowlisted registered tool names (others become "unknown"),
// sequence number, UTC timestamp, and ok status — never queries or vault text.
type mcpAuditEntry struct {
	Seq       int    `json:"seq"`
	TSUTC     string `json:"ts_utc"`
	Tool      string `json:"tool"`
	OK        bool   `json:"ok"`
	PrevHash  string `json:"prev_hash"`
	EntryHash string `json:"entry_hash"`
}

func normalizeMCPAuditTool(tool string) string {
	switch tool {
	case "xyz_memory_stats", "xyz_memory_search", mcpForgetTool, mcpProposeTool, mcpReadTool, mcpOpenTool, "xyz_cosmos_reach", "xyz_cosmos_path":
		return tool
	default:
		return "unknown"
	}
}

func computeMCPAuditHash(e mcpAuditEntry) string {
	payload := fmt.Sprintf("xyz-mcp-audit-v1|%d|%s|%s|%t|%s", e.Seq, e.TSUTC, e.Tool, e.OK, e.PrevHash)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func mcpAuditLogPath() string {
	return strings.TrimSpace(os.Getenv("XYZ_MCP_AUDIT_LOG"))
}

func recordMCPAuditEvent(tool string, ok bool) {
	path := mcpAuditLogPath()
	if path == "" {
		return
	}
	_ = appendMCPAuditEntry(path, normalizeMCPAuditTool(tool), ok)
}

func appendMCPAuditEntry(path, tool string, ok bool) error {
	mcpAuditMu.Lock()
	defer mcpAuditMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	unlock, err := lockMCPAudit(path)
	if err != nil {
		return err
	}
	defer unlock()

	tool = normalizeMCPAuditTool(tool)

	var existing []byte
	prevHash := mcpAuditGenesisHash
	nextSeq := 1

	raw, err := os.ReadFile(path)
	if err == nil && len(bytes.TrimSpace(raw)) > 0 {
		count, lastHash, err := verifyMCPAuditBytes(raw)
		if err != nil {
			return err
		}
		existing = bytes.TrimRight(raw, "\r\n")
		existing = append(existing, '\n')
		prevHash = lastHash
		nextSeq = count + 1
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}

	entry := mcpAuditEntry{
		Seq:      nextSeq,
		TSUTC:    time.Now().UTC().Format(time.RFC3339Nano),
		Tool:     tool,
		OK:       ok,
		PrevHash: prevHash,
	}
	entry.EntryHash = computeMCPAuditHash(entry)
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	out := make([]byte, 0, len(existing)+len(line)+1)
	out = append(out, existing...)
	out = append(out, line...)
	out = append(out, '\n')
	return writePrivateBytes(path, out)
}

func verifyMCPAuditBytes(raw []byte) (int, string, error) {
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 1 && strings.TrimSpace(lines[0]) == "" {
		return 0, mcpAuditGenesisHash, nil
	}
	prevHash := mcpAuditGenesisHash
	for i, line := range lines {
		var e mcpAuditEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return i, "", fmt.Errorf("ERR_MCP_AUDIT_JSON:line=%d:%w", i+1, err)
		}
		if e.Seq != i+1 {
			return i, "", fmt.Errorf("ERR_MCP_AUDIT_SEQ:line=%d:got=%d", i+1, e.Seq)
		}
		if subtle.ConstantTimeCompare([]byte(e.PrevHash), []byte(prevHash)) != 1 {
			return i, "", fmt.Errorf("ERR_MCP_AUDIT_BROKEN_CHAIN:line=%d", i+1)
		}
		want := computeMCPAuditHash(e)
		if subtle.ConstantTimeCompare([]byte(e.EntryHash), []byte(want)) != 1 {
			return i, "", fmt.Errorf("ERR_MCP_AUDIT_TAMPERED:line=%d", i+1)
		}
		prevHash = e.EntryHash
	}
	return len(lines), prevHash, nil
}
