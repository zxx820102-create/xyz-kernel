package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strconv"
)

const mcpForgetTool = "xyz_memory_forget"

// Existing MCP clients stay read-only. A tool call cannot grant this capability.
func mcpForgetEnabled() bool {
	return os.Getenv("XYZ_MCP_ALLOW_FORGET") == "1" && normalizeMCPAuditTool(mcpForgetTool) == mcpForgetTool
}

func mcpForgetDefinition() map[string]any {
	return map[string]any{
		"name": mcpForgetTool, "description": forgetWarning,
		"annotations": map[string]bool{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": true, "openWorldHint": false},
		"inputSchema": map[string]any{
			"type": "object", "required": []string{"id", "confirm"}, "additionalProperties": false,
			"properties": map[string]any{
				"id":         map[string]any{"type": "string", "pattern": digest.String()},
				"confirm":    map[string]any{"type": "boolean", "enum": []bool{true}},
				"no_receipt": map[string]any{"type": "boolean", "default": false},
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

func handleMCPForget(dir string, key [32]byte, id any, raw json.RawMessage) (mcpResponse, bool) {
	if !mcpForgetEnabled() {
		return mcpErrorResp(id, mcpErrInvalidParams, "unknown tool"), false
	}
	fields := forgetFields(raw, "name", "arguments", "_meta")
	recordID, opt, ok := confirmedForgetID(fields["arguments"])
	switch id.(type) {
	case string, int, float64:
	default:
		return mcpErrorResp(id, mcpErrInvalidParams, "invalid params"), false
	}
	if !ok {
		return mcpErrorResp(id, mcpErrInvalidParams, "invalid params"), false
	}
	n, err := forgetRecord(dir, key, recordID, opt)
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error()), false
	}
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": strconv.Itoa(n)}}}}, opt.noReceipt
}
