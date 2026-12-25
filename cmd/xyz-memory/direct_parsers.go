package main

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// withMeta adds the time, title and conversation an export carries. Only what is
// really there is written: a missing or unreadable time stays missing, never guessed.
func withMeta(r record, t time.Time, title, conv string) record {
	if !t.IsZero() {
		if s := t.UTC().Format(timeLayout); validTime(s) {
			r["time"] = s
		}
	}
	title = strings.TrimSpace(title)
	if len(title) > maxTitle {
		title = title[:maxTitle]
		for !utf8.ValidString(title) {
			title = title[:len(title)-1]
		}
	}
	if title != "" {
		r["title"] = title
	}
	if convRe.MatchString(conv) {
		r["conv"] = conv
	}
	return r
}

// unixTime keeps the fraction of a second: it only decides the order of two
// messages inside one second. What is stored (withMeta) is whole seconds.
func unixTime(v any) time.Time {
	f, ok := v.(float64)
	if !ok || f <= 0 || f >= 1<<32 {
		return time.Time{}
	}
	sec := int64(f)
	return time.Unix(sec, int64((f-float64(sec))*1e9)).UTC()
}

func isoTime(v any) time.Time {
	s, _ := v.(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

func str(v any) string { s, _ := v.(string); return s }

// tryParsePlatformExportJSON directly parses ChatGPT or Claude conversations.json exports
// in pure Go stdlib so everyday users can drag-and-drop them straight into Studio.
func tryParsePlatformExportJSON(source, srcSHA string, raw []byte, seats ...seatIndex) ([]record, bool) {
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
		at := seat{file: srcSHA, conv: ci}
		if mapping, ok := conv["mapping"].(map[string]any); ok {
			out = append(out, extractChatGPTMapping(source, at, mapping, str(conv["title"]), firstNonEmpty(str(conv["conversation_id"]), str(conv["id"])), seats)...)
			continue
		}
		if msgs, ok := conv["chat_messages"].([]any); ok {
			out = append(out, extractClaudeMessages(source, at, msgs, str(conv["name"]), str(conv["uuid"]), seats)...)
		}
	}
	return out, len(out) > 0
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func extractChatGPTMapping(source string, at seat, mapping map[string]any, title, conv string, seats []seatIndex) []record {
	if source == "text" {
		source = "chatgpt"
	}
	nodeIDs := make([]string, 0, len(mapping))
	for id := range mapping {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)

	type timed struct {
		r record
		t time.Time
	}
	var got []timed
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
			t := unixTime(msg["create_time"])
			at.kind, at.node = "cg", nid
			got = append(got, timed{withMeta(at.record(source, role, text, conv, nid, seats), t, title, conv), t})
		}
	}
	// Node IDs are random, so ID order says nothing: put the conversation in the
	// order it was written. Messages with no time follow, in ID order.
	sort.SliceStable(got, func(i, j int) bool {
		a, b := got[i].t, got[j].t
		if a.IsZero() != b.IsZero() {
			return !a.IsZero()
		}
		return !a.IsZero() && a.Before(b)
	})
	out := make([]record, len(got))
	for i, g := range got {
		out[i] = g.r
	}
	return out
}

func extractClaudeMessages(source string, at seat, msgs []any, title, conv string, seats []seatIndex) []record {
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
			at.kind, at.node = "cl", strconv.Itoa(mi)
			out = append(out, withMeta(at.record(source, role, text, conv, str(m["uuid"]), seats), isoTime(m["created_at"]), title, conv))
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
