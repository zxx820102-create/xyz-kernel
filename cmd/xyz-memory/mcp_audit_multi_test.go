package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestMCPAuditHelper is not a test on its own: TestMCPAuditCrossProcess runs
// the test binary again with these variables set, once per child process.
func TestMCPAuditHelper(t *testing.T) {
	path := os.Getenv("XYZ_TEST_AUDIT_CHILD")
	if path == "" {
		t.Skip("helper process only")
	}
	n, _ := strconv.Atoi(os.Getenv("XYZ_TEST_AUDIT_N"))
	start := os.Getenv("XYZ_TEST_AUDIT_START")
	for deadline := time.Now().Add(30 * time.Second); ; {
		if _, err := os.Stat(start); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("start signal never came")
		}
		time.Sleep(time.Millisecond)
	}
	for i := 0; i < n; i++ {
		if err := appendMCPAuditEntry(path, mcpForgetTool, false); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}
}

// Two AI clients (say Claude Desktop and Cursor) share one audit file from the
// Studio config. Every call from every process must leave its own line.
func TestMCPAuditCrossProcess(t *testing.T) {
	if os.Getenv("XYZ_TEST_AUDIT_CHILD") != "" {
		t.Skip("inside helper")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp_audit.jsonl")
	start := filepath.Join(dir, "go")
	const procs, each = 8, 20
	cmds := make([]*exec.Cmd, procs)
	for i := range cmds {
		c := exec.Command(os.Args[0], "-test.run=^TestMCPAuditHelper$", "-test.count=1")
		c.Env = append(os.Environ(), "XYZ_TEST_AUDIT_CHILD="+path, "XYZ_TEST_AUDIT_N="+strconv.Itoa(each), "XYZ_TEST_AUDIT_START="+start)
		if err := c.Start(); err != nil {
			t.Fatalf("start child %d: %v", i, err)
		}
		cmds[i] = c
	}
	time.Sleep(200 * time.Millisecond)
	if err := os.WriteFile(start, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("child %d: %v", i, err)
		}
	}
	n, err := verifyMCPAuditChain(path)
	if err != nil {
		t.Fatalf("chain: %v", err)
	}
	if want := procs * each; n != want {
		t.Fatalf("audit lines lost across processes: got %d, want %d", n, want)
	}
}
