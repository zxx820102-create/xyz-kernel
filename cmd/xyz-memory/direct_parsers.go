package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// tryParsePlatformExportJSON directly parses ChatGPT or Claude conversations.json exports
// in pure Go stdlib so everyday users can drag-and-drop them straight into Studio.
func tryParsePlatformExportJSON(source, srcSHA string, raw []byte) ([]record, bool) {
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil || len(list) == 0 {
		var single map[string]any
		if json.Unmarshal(raw, &single) != nil || len(single) == 0 {
			return nil, false
		}
		list = []map[string]any{single}
	}
	var out []record
	for ci, conv := range list {
		if mapping, ok := conv["mapping"].(map[string]any); ok {
			out = append(out, extractChatGPTMapping(source, srcSHA, ci, mapping)...)
			continue
		}
		if msgs, ok := conv["chat_messages"].([]any); ok {
			out = append(out, extractClaudeMessages(source, srcSHA, ci, msgs)...)
		}
	}
	return out, len(out) > 0
}

func extractChatGPTMapping(source, srcSHA string, convIdx int, mapping map[string]any) []record {
	if source == "text" {
		source = "chatgpt"
	}
	nodeIDs := make([]string, 0, len(mapping))
	for id := range mapping {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)

	var out []record
	for _, nid := range nodeIDs {
		node, _ := mapping[nid].(map[string]any)
		msg, _ := node["message"].(map[string]any)
		if msg == nil {
			continue
		}
		author, _ := msg["author"].(map[string]any)
		role, _ := author["role"].(string)
		if role != "user" && role != "assistant" {
			continue
		}
		content, _ := msg["content"].(map[string]any)
		parts, _ := content["parts"].([]any)
		var buf []string
		for _, p := range parts {
			if s, ok := p.(string); ok && strings.TrimSpace(s) != "" {
				buf = append(buf, strings.TrimSpace(s))
			}
		}
		text := strings.Join(buf, "\n")
		if text != "" && len(text) <= maxText {
			out = append(out, makeRecord(source, srcSHA, fmt.Sprintf("cg:%d:%s", convIdx, nid), role, text))
		}
	}
	return out
}

func extractClaudeMessages(source, srcSHA string, convIdx int, msgs []any) []record {
	if source == "text" {
		source = "claude"
	}
	var out []record
	for mi, rawMsg := range msgs {
		m, _ := rawMsg.(map[string]any)
		sender, _ := m["sender"].(string)
		role := ""
		if sender == "human" {
			role = "user"
		} else if sender == "assistant" {
			role = "assistant"
		} else {
			continue
		}
		text := claudeMessageText(m)
		if text != "" && len(text) <= maxText {
			out = append(out, makeRecord(source, srcSHA, fmt.Sprintf("cl:%d:%d", convIdx, mi), role, text))
		}
	}
	return out
}

func claudeMessageText(m map[string]any) string {
	if blocks, ok := m["content"].([]any); ok && len(blocks) > 0 {
		var buf []string
		for _, b := range blocks {
			bm, _ := b.(map[string]any)
			if bm["type"] == "text" {
				if t, ok := bm["text"].(string); ok && strings.TrimSpace(t) != "" {
					buf = append(buf, strings.TrimSpace(t))
				}
			}
		}
		if len(buf) > 0 {
			return strings.Join(buf, "\n")
		}
	}
	s, _ := m["text"].(string)
	return strings.TrimSpace(s)
}
