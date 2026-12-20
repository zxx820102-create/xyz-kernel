package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const mcpForgetTool = "xyz_memory_forget"

// Existing MCP clients stay read-only. A tool call cannot grant this capability.
// Without an audit file the tool stays off, so every forget call is recorded.
func mcpForgetEnabled() bool {
	return os.Getenv("XYZ_MCP_ALLOW_FORGET") == "1" && mcpAuditLogPath() != "" && normalizeMCPAuditTool(mcpForgetTool) == mcpForgetTool
}

// Candidate wording (候选措辞). Goes to stderr: stdout carries JSON-RPC.
const mcpForgetNeedsAuditText = "XYZ_MCP_ALLOW_FORGET=1 这次没生效：要同时设 XYZ_MCP_AUDIT_LOG（Studio 生成的配置已带），删除交接工具才会出现。/ XYZ_MCP_ALLOW_FORGET=1 is ignored: also set XYZ_MCP_AUDIT_LOG (the config Studio generates already does) to offer the forget handoff."

// Candidate wording (候选措辞). An AI cannot confirm a deletion: even with
// XYZ_MCP_ALLOW_FORGET=1 the tool only returns the steps the person runs.
const mcpForgetDescription = "不会删除任何东西：只把删除这条记忆的步骤交给本人，由本人在这台电脑的终端或 Studio 里确认后才删。/ Deletes nothing. Returns the steps the person runs on this computer (terminal or Studio) to delete this memory themselves."

func mcpForgetDefinition() map[string]any {
	return map[string]any{
		"name": mcpForgetTool, "description": mcpForgetDescription,
		"annotations": map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		"inputSchema": map[string]any{
			"type": "object", "required": []string{"id"}, "additionalProperties": false,
			"properties": map[string]any{
				"id": map[string]any{"type": "string", "pattern": digest.String()},
			},
		},
	}
}

// Destructive requests must not accept case aliases, duplicate fields,
// trailing values or ambiguous IDs. Use the same rules for Studio and MCP.
func forgetFields(raw []byte, allowed ...string) map[string]json.RawMessage {
	d := json.NewDecoder(bytes.NewReader(raw))
	if !tokenIs(d, json.Delim('{')) {
		return nil
	}
	fields := make(map[string]json.RawMessage)
	for d.More() {
		k, err := d.Token()
		name, ok := k.(string)
		if err != nil || !ok || !slices.Contains(allowed, name) || fields[name] != nil {
			return nil
		}
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return nil
		}
		fields[name] = value
	}
	if !tokenIs(d, json.Delim('}')) {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	return fields
}

func confirmedForgetID(raw []byte) (string, forgetOptions, bool) {
	fields := forgetFields(raw, "id", "confirm", "no_receipt")
	var id string
	if string(fields["confirm"]) != "true" || json.Unmarshal(fields["id"], &id) != nil || !digest.MatchString(id) {
		return "", forgetOptions{}, false
	}
	switch string(fields["no_receipt"]) {
	case "", "false":
		return id, forgetOptions{}, true
	case "true":
		return id, forgetOptions{noReceipt: true}, true
	default:
		return "", forgetOptions{}, false
	}
}

// mcpForgetArgs accepts {"id"} and, for older clients, "confirm":true, which
// counts for nothing. no_receipt is refused: only the person may choose it.
func mcpForgetArgs(raw []byte) (id string, noReceipt, ok bool) {
	fields := forgetFields(raw, "id", "confirm", "no_receipt")
	if fields == nil {
		return "", false, false
	}
	if _, asked := fields["no_receipt"]; asked {
		return "", true, false
	}
	if c, sent := fields["confirm"]; sent && string(c) != "true" {
		return "", false, false
	}
	if json.Unmarshal(fields["id"], &id) != nil || !digest.MatchString(id) {
		return "", false, false
	}
	return id, false, true
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// mcpDefaultVault reports whether dir is the vault a bare "xyz-memory forget ID"
// opens. The reply goes to the AI service, so it never carries local paths.
func mcpDefaultVault(dir string) bool {
	base, err := defaultMemoryDir()
	return err == nil && filepath.Clean(dir) == filepath.Join(base, "vault")
}

// Candidate wording (候选措辞).
func mcpForgetHandoff(recordID string, defaultVault bool) string {
	command := "xyz-memory forget " + recordID
	zhVault, enVault := "", ""
	if !defaultVault {
		zhVault = "   这个库不在默认位置：请在命令后面加上你 MCP 配置里的那组 --key 和 --dir。\n"
		enVault = "   This vault is not in the default place: add the --key and --dir from your MCP config.\n"
	}
	return "AI 不能替你删除，这次什么都没删。要删这条，请你本人在这台电脑上选一种做法：\n" +
		"1. 在你自己的终端里运行：" + command + "\n" + zhVault + "   它会先给你看要删的是哪一条；确认后，在同一条命令后面加 --yes 再运行一次。\n" +
		"2. 在 Studio 里搜到这条，点删除。\n" +
		"删除后会在库目录留一张删除回执（只有校验值和时间，没有正文）。\n" + forgetWarning + "\n\n" +
		"The AI cannot delete for you; nothing was deleted. To delete this memory, do one of these yourself on this computer:\n" +
		"1. In your own terminal run: " + command + "\n" + enVault + "   It shows the entry first; to confirm, run the same command again with --yes.\n" +
		"2. Find it in Studio and click delete.\n" +
		"A deletion receipt (a check value and the time, no text) is kept in the vault folder.\n" + forgetWarningEN + "\n\n" +
		"给 AI：请把上面的步骤原样转给本人，不要替本人运行。/ To the AI: pass these steps to the person as written; do not run them yourself."
}

const mcpNoReceiptRefusal = "no_receipt 只能由你本人在终端或 Studio 里选，AI 不能要求删除不留回执；什么都没删。 / no_receipt is only for the person in the terminal or Studio; an AI cannot ask for it. Nothing was deleted."

func handleMCPForget(dir string, key [32]byte, id any, raw json.RawMessage) mcpResponse {
	if !mcpForgetEnabled() {
		return mcpErrorResp(id, mcpErrInvalidParams, "unknown tool")
	}
	switch id.(type) {
	case string, int, float64:
	default:
		return mcpErrorResp(id, mcpErrInvalidParams, "invalid params")
	}
	fields := forgetFields(raw, "name", "arguments", "_meta")
	recordID, noReceipt, ok := mcpForgetArgs(fields["arguments"])
	if noReceipt {
		return mcpErrorResp(id, mcpErrInvalidParams, mcpNoReceiptRefusal)
	}
	if !ok {
		return mcpErrorResp(id, mcpErrInvalidParams, "invalid params")
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error())
	}
	text := forgetAbsentPreview
	if snap.byID[recordID] != nil {
		text = mcpForgetHandoff(recordID, mcpDefaultVault(dir))
	}
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}}
}
