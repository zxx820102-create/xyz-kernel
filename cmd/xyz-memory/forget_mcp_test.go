package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func (f forgetFixture) rpc(t *testing.T, request string, wantError bool) string {
	t.Helper()
	var out bytes.Buffer
	if err := serveMCP(f.dir, f.key, "", strings.NewReader(request+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var r mcpResponse
	if json.Unmarshal(out.Bytes(), &r) != nil || r.JSONRPC != "2.0" || (r.Error != nil) != wantError {
		t.Fatalf("unexpected MCP result, want error=%t: %s", wantError, out.String())
	}
	return out.String()
}

// An AI cannot delete through MCP, even with XYZ_MCP_ALLOW_FORGET=1 and
// confirm:true. The tool hands the person the steps; the person deletes on
// this computer, which keeps a receipt. Every MCP call leaves an audit line.
func TestForgetMCP(t *testing.T) {
	f := newForgetFixture(t)
	log := filepath.Join(t.TempDir(), "audit.jsonl")
	t.Setenv("XYZ_MCP_AUDIT_LOG", log)
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "")
	id := f.rows[1]["id"]
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	search := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"xyz_memory_search","arguments":{"query":"` + f.rows[1]["text"] + `"}}}`
	forget := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"xyz_memory_forget","arguments":{"id":"` + id + `","confirm":true}}}`
	before := forgetFiles(t, f.dir)
	if strings.Contains(f.rpc(t, list, false), "xyz_memory_forget") || strings.Contains(f.rpc(t, search, false), id) {
		t.Fatal("changed default read-only client")
	}
	f.rpc(t, forget, true)
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "1")
	tools := f.rpc(t, list, false)
	for _, s := range []string{`"xyz_memory_forget"`, `"required":["id"]`, `"destructiveHint":false`, `"readOnlyHint":true`, "不会删除"} {
		if !strings.Contains(tools, s) {
			t.Fatalf("missing tool declaration %q", s)
		}
	}
	if !strings.Contains(f.rpc(t, search, false), id) {
		t.Fatal("enabled client cannot obtain the full record ID")
	}
	for _, req := range []string{forget, strings.Replace(forget, `,"confirm":true`, "", 1)} {
		out := f.rpc(t, req, false)
		for _, s := range []string{"xyz-memory forget " + id, "--yes", "Studio", "这条记忆会从本机删除，无法恢复", "这次什么都没删", "MCP 配置里的那组 --key 和 --dir"} {
			if !strings.Contains(out, s) {
				t.Fatalf("handoff misses %q: %s", s, out)
			}
		}
		if strings.Contains(out, f.rows[1]["text"]) || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
			t.Fatal("an AI request changed the vault or echoed the text")
		}
		if strings.Contains(out, f.dir) || strings.Contains(out, f.keyPath) || strings.Contains(out, filepath.Dir(f.dir)) {
			t.Fatalf("handoff sends a local path to the AI service: %s", out)
		}
	}
	if f.cli(t, "--yes") != forgetResultText(1, true) {
		t.Fatal("the person could not delete in the terminal")
	}
	f.checkReceipt(t)
	if out := f.rpc(t, forget, false); !strings.Contains(out, "本机库里没有这个 ID") {
		t.Fatalf("deleted ID still handed off: %s", out)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(id)) || bytes.Contains(raw, []byte(f.rows[1]["text"])) {
		t.Fatal("audit contains arguments")
	}
	if n, err := verifyMCPAuditChain(log); err != nil || n != 6 {
		t.Fatalf("expected all 6 calls audited: %d %v", n, err)
	}
	var statuses []bool
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var entry map[string]any
		if json.Unmarshal(line, &entry) != nil {
			t.Fatal("bad audit")
		}
		if entry["tool"] == "xyz_memory_forget" {
			statuses = append(statuses, entry["ok"] == true)
		}
	}
	if !reflect.DeepEqual(statuses, []bool{false, true, true, true}) {
		t.Fatalf("forget missing from allowlist or incorrect outcomes: %v", statuses)
	}
	f.checkViews(t, false)
}

// no_receipt stays a choice for the person in the terminal or Studio only.
func TestForgetMCPRejectsNoReceipt(t *testing.T) {
	f := newForgetFixture(t)
	log := filepath.Join(t.TempDir(), "audit.jsonl")
	t.Setenv("XYZ_MCP_AUDIT_LOG", log)
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "1")
	before := forgetFiles(t, f.dir)
	if strings.Contains(f.rpc(t, `{"jsonrpc":"2.0","method":"tools/list","id":1}`, false), "no_receipt") {
		t.Fatal("MCP still offers no_receipt")
	}
	for i, v := range []string{"true", "false"} {
		req := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"xyz_memory_forget","arguments":{"id":"` + f.rows[1]["id"] + `","confirm":true,"no_receipt":` + v + `}}}`
		if out := f.rpc(t, req, true); !strings.Contains(out, "no_receipt") {
			t.Fatalf("rejection does not explain itself: %s", out)
		}
		if n, err := verifyMCPAuditChain(log); err != nil || n != i+1 {
			t.Fatalf("rejected call not audited: %d %v", n, err)
		}
	}
	if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) || f.cli(t, "--verify-receipt") != receiptResultText(false) {
		t.Fatal("rejected request changed the vault")
	}
	f.checkViews(t, true)
}

// The README example config sets no audit file. Then the forget tool stays
// off, so no MCP forget call can go unrecorded.
func TestForgetMCPNeedsAuditLog(t *testing.T) {
	f := newForgetFixture(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "1")
	t.Setenv("XYZ_MCP_AUDIT_LOG", "")
	before := forgetFiles(t, f.dir)
	if strings.Contains(f.rpc(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, false), mcpForgetTool) {
		t.Fatal("forget offered without an audit file")
	}
	f.rpc(t, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"xyz_memory_forget","arguments":{"id":"`+f.rows[1]["id"]+`","confirm":true}}}`, true)
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatalf("unexpected writes: %v %v", entries, err)
	}
}

func TestForgetMCPInvalid(t *testing.T) {
	f := newForgetFixture(t)
	t.Setenv("XYZ_MCP_ALLOW_FORGET", "1")
	t.Setenv("XYZ_MCP_AUDIT_LOG", filepath.Join(t.TempDir(), "audit.jsonl"))
	id := f.rows[1]["id"]
	req := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"xyz_memory_forget","arguments":{"id":"` + id + `","confirm":true}}}`
	before := forgetFiles(t, f.dir)
	for _, change := range [][2]string{
		{`"params":`, `"params":{},"params":`}, {`"id":1,`, `"id":false,`},
		{`"id":1,`, ""}, {`"jsonrpc":"2.0"`, `"jsonrpc":"1.0"`}, {id, id[:12]},
		{`"confirm":true`, `"confirm":false`}, {`"confirm":true`, `"confirm":"true"`},
		{`"confirm":true`, `"confirm":false,"confirm":true`},
		{`"confirm":true`, `"Confirm":true`}, {`"confirm":true`, `"confirm":true,"force":true`},
		{`"name":`, `"name":"xyz_memory_search","name":`},
		{`"arguments":`, `"arguments":{},"arguments":`},
		{`"id":"`, `"id":"bad","id":"`},
	} {
		f.rpc(t, strings.Replace(req, change[0], change[1], 1), true)
	}
	if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("bad parameters changed vault")
	}
	f.key[0] ^= 1
	if !strings.Contains(f.rpc(t, req, true), `"code":-32000`) || !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("expected a server error and no write with the wrong key")
	}
}
