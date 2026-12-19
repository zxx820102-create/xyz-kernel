package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func verifyMCPAuditChain(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	n, _, err := verifyMCPAuditBytes(raw)
	return n, err
}

func TestMCPAuditHashChainTamperDetect(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "vault.key")
	if err := initialize(keyPath); err != nil {
		t.Fatalf("init key: %v", err)
	}
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	auditPath := filepath.Join(dir, "mcp_audit.jsonl")
	t.Setenv("XYZ_MCP_AUDIT_LOG", auditPath)

	// Run 3 MCP tool calls (2 registered + 1 unregistered tool carrying sensitive-looking name)
	// to prove hash-chaining, zero query leakage, and "unknown" tool normalization.
	reqs := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"xyz_memory_stats","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"xyz_memory_search","arguments":{"query":"TOP_SECRET_PASSWORD_999"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"secret-client-probe@example.com","arguments":{}}}`,
	}, "\n") + "\n"
	var out strings.Builder
	if err := serveMCP(dir, key, "", strings.NewReader(reqs), &out); err != nil {
		t.Fatalf("serveMCP: %v", err)
	}

	count, err := verifyMCPAuditChain(auditPath)
	if err != nil || count != 3 {
		t.Fatalf("expected 3 valid audit entries, got count=%d err=%v", count, err)
	}
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit: %v", err)
	}
	if strings.Contains(string(raw), "TOP_SECRET_PASSWORD_999") {
		t.Fatalf("audit log leaked raw query text: %s", string(raw))
	}
	if strings.Contains(string(raw), "secret-client-probe@example.com") || !strings.Contains(string(raw), `"tool":"unknown"`) {
		t.Fatalf("unregistered tool name must be normalized to unknown, got: %s", string(raw))
	}

	tampered := strings.Replace(string(raw), `"ok":false`, `"ok":true`, 1)
	tamperPath := filepath.Join(dir, "tampered.jsonl")
	if err := os.WriteFile(tamperPath, []byte(tampered), 0o600); err != nil {
		t.Fatalf("write tampered: %v", err)
	}
	if _, err := verifyMCPAuditChain(tamperPath); err == nil || !strings.Contains(err.Error(), "ERR_MCP_AUDIT_TAMPERED") {
		t.Fatalf("expected ERR_MCP_AUDIT_TAMPERED, got %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	deletedPath := filepath.Join(dir, "deleted.jsonl")
	if err := os.WriteFile(deletedPath, []byte(strings.Join(lines[1:], "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write deleted: %v", err)
	}
	if _, err := verifyMCPAuditChain(deletedPath); err == nil || !strings.Contains(err.Error(), "ERR_MCP_AUDIT_SEQ") {
		t.Fatalf("expected ERR_MCP_AUDIT_SEQ, got %v", err)
	}

	if err := appendMCPAuditEntry(tamperPath, "xyz_memory_stats", true); err == nil {
		t.Fatalf("expected append onto tampered audit log to fail closed")
	}
}
