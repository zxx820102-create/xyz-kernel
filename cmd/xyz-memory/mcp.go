package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	mcpErrInvalidParams = -32602
	mcpErrServer        = -32000
)

func mcpErrorResp(id any, code int, msg string) mcpResponse {
	return mcpResponse{JSONRPC: "2.0", ID: id, Error: map[string]any{"code": code, "message": msg}}
}

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

// serveMCP runs a zero-dependency, read-only Model Context Protocol (MCP)
// JSON-RPC 2.0 server over stdio so Claude Desktop, Cursor, Antigravity, Codex,
// Windsurf, and any MCP-capable AI client can search local encrypted .xyze
// vaults. The vault files stay here, but every entry returned goes to the AI
// client and from there to the AI service it uses.
func serveMCP(dir string, key [32]byte, cosmosPath string, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 2<<20)
	enc := json.NewEncoder(out)
	sess := newMCPSession()
	if os.Getenv("XYZ_MCP_ALLOW_FORGET") == "1" && !mcpForgetEnabled() {
		fmt.Fprintln(os.Stderr, mcpForgetNeedsAuditText)
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req mcpRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(mcpResponse{JSONRPC: "2.0", Error: map[string]any{"code": -32700, "message": "parse error"}})
			continue
		}
		if req.ID == nil && strings.HasPrefix(req.Method, "notifications/") {
			continue
		}
		if req.Method == "tools/call" && mcpForgetEnabled() && forgetFields([]byte(line), "jsonrpc", "id", "method", "params") == nil {
			recordMCPAuditEvent("invalid_params", false)
			if err := enc.Encode(mcpErrorResp(req.ID, mcpErrInvalidParams, "invalid params")); err != nil {
				return err
			}
			continue
		}
		resp := handleMCPRequest(sess, dir, key, cosmosPath, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func handleMCPRequest(sess *mcpSession, dir string, key [32]byte, cosmosPath string, req mcpRequest) mcpResponse {
	switch req.Method {
	case "initialize":
		return mcpResponse{
			JSONRPC: "2.0", ID: req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]string{"name": "xyz-memory", "version": "1.0.0"},
			},
		}
	case "tools/list":
		tools := []map[string]any{
			{
				"name":        "xyz_memory_stats",
				"description": "Return encrypted volume count and per-platform record totals (no private text).",
				"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			},
			{
				"name":        "xyz_memory_search",
				"description": "Search the local encrypted memory vault by keyword (at least 2 characters), optional source filter, and optional limit (1-10). Every entry returned is passed to your AI client, and from there to the AI service it uses. One connection can read at most 100 different entries; for more, the person opens Studio on this computer.",
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query":  map[string]any{"type": "string"},
						"source": map[string]any{"type": "string"},
						"limit":  map[string]any{"type": "integer"},
					},
				},
			},
		}
		if mcpForgetEnabled() {
			tools = append(tools, mcpForgetDefinition())
		}
		if cosmosPath != "" {
			tools = append(tools,
				map[string]any{
					"name":        "xyz_cosmos_reach",
					"description": "Return verified ADR 0005 138Ga cosmic spacetime chain reachability and Merkle root from the attached public cosmos.xyz capsule.",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
				},
				map[string]any{
					"name":        "xyz_cosmos_path",
					"description": "Return the verified shortest 138Ga causal transmission path from the Big Bang to a target node ID or label in the attached public cosmos.xyz capsule.",
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"target":  map[string]any{"type": "string"},
							"mode":    map[string]any{"type": "string"},
							"capsule": map[string]any{"type": "string"},
						},
						"required": []string{"target"},
					},
				},
			)
		}
		return mcpResponse{
			JSONRPC: "2.0", ID: req.ID,
			Result: map[string]any{"tools": tools},
		}
	case "tools/call":
		if req.JSONRPC != "2.0" && mcpForgetEnabled() {
			recordMCPAuditEvent("invalid_params", false)
			return mcpErrorResp(req.ID, mcpErrInvalidParams, "invalid params")
		}
		return handleMCPToolCall(sess, dir, key, cosmosPath, req.ID, req.Params)
	default:
		return mcpResponse{
			JSONRPC: "2.0", ID: req.ID,
			Error: map[string]any{"code": -32601, "message": "method not found"},
		}
	}
}

func handleMCPToolCall(sess *mcpSession, dir string, key [32]byte, cosmosPath string, id any, raw json.RawMessage) mcpResponse {
	var call struct {
		Name      string `json:"name"`
		Arguments struct {
			Query   string `json:"query"`
			Source  string `json:"source"`
			Limit   int    `json:"limit"`
			Target  string `json:"target"`
			Mode    string `json:"mode"`
			Capsule string `json:"capsule"`
		} `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &call); err != nil {
		recordMCPAuditEvent("invalid_params", false)
		return mcpResponse{JSONRPC: "2.0", ID: id, Error: map[string]any{"code": -32602, "message": "invalid params"}}
	}
	var resp mcpResponse
	if call.Name == mcpForgetTool {
		// Every forget request is audited; MCP cannot opt out of receipts.
		resp = handleMCPForget(dir, key, id, raw)
	} else {
		resp = dispatchMCPToolCall(sess, dir, key, cosmosPath, id, call.Name, call.Arguments.Query, call.Arguments.Source, call.Arguments.Limit, call.Arguments.Target, call.Arguments.Mode, call.Arguments.Capsule)
	}
	recordMCPAuditEvent(call.Name, resp.Error == nil && !mcpRefused(resp))
	return resp
}

func dispatchMCPToolCall(sess *mcpSession, dir string, key [32]byte, cosmosPath string, id any, name, query, source string, limit int, target, mode, capName string) mcpResponse {
	switch name {
	case "xyz_memory_stats":
		res, err := vaultStatsDir(dir, key)
		if err != nil {
			return mcpErrorResp(id, mcpErrServer, err.Error())
		}
		stats := map[string]any{"volumes": res.Volumes, "total": res.Total, "by_source": res.BySource}
		if n := staleNoticeForAI(res.StaleVolumes, res.ReceiptsUnreadable) + res.listNotice(); n != "" {
			stats["notice"] = n
		}
		summary, _ := json.Marshal(stats)
		return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": string(summary)}}}}
	case "xyz_memory_search":
		if mcpQueryTooShort(query) {
			return mcpToolRefusal(id, mcpShortQueryText)
		}
		res, err := searchVaultDir(dir, key, query, source, mcpClampLimit(limit))
		if err != nil {
			return mcpErrorResp(id, mcpErrServer, err.Error())
		}
		ids := make([]string, len(res.Matches))
		for i, m := range res.Matches {
			ids[i] = m.ID
		}
		if !sess.admit(ids) {
			return mcpToolRefusal(id, mcpBudgetText(len(sess.seen), sess.maxDistinct))
		}
		var b strings.Builder
		showFullID := mcpForgetEnabled()
		fmt.Fprintf(&b, "Found %d match(es) across %d encrypted volume(s):\n", len(res.Matches), res.Volumes)
		for _, m := range res.Matches {
			recordID := m.ID
			if !showFullID {
				recordID = recordID[:12]
			}
			fmt.Fprintf(&b, "- [%s | %s | %s] %s\n", m.Source, m.Role, recordID, m.Text)
		}
		b.WriteString(staleNoticeForAI(res.StaleVolumes, res.ReceiptsUnreadable) + res.listNotice())
		return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": b.String()}}}}
	case "xyz_cosmos_reach":
		if cosmosPath == "" {
			return mcpErrorResp(id, mcpErrInvalidParams, "no cosmos.xyz capsule attached")
		}
		return handleMCPCosmosReach(dir, cosmosPath, id)
	case "xyz_cosmos_path":
		if cosmosPath == "" {
			return mcpErrorResp(id, mcpErrInvalidParams, "no cosmos.xyz capsule attached")
		}
		return handleMCPCosmosPath(dir, cosmosPath, id, capName, target, mode)
	default:
		return mcpErrorResp(id, mcpErrInvalidParams, "unknown tool")
	}
}
