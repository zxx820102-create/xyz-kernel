package main

import (
	"encoding/json"
	"testing"
)

// ChatGPT 的回答常在提问后不到一秒生成。存的时间可以只到秒，但排先后要用原始的小数，
// 不能让同一秒内的提问和回答按随机节点 ID 颠倒。
func TestSameSecondQuestionStaysBeforeAnswer(t *testing.T) {
	msg := func(role, text string, ct float64) map[string]any {
		return map[string]any{"message": map[string]any{
			"author": map[string]any{"role": role}, "create_time": ct,
			"content": map[string]any{"parts": []any{text}},
		}}
	}
	base := 1781510400.0 // 一个整秒
	raw, _ := json.Marshal([]any{map[string]any{
		"title": "同一秒", "conversation_id": "conv-same-1",
		"mapping": map[string]any{
			"a-answer":   msg("assistant", "回答在同一秒的后半", base+0.9),
			"b-question": msg("user", "提问在同一秒的前半", base+0.2),
		},
	}})
	rows, err := parseDirectInput("chatgpt", "conversations.json", raw)
	if err != nil || len(rows) != 2 {
		t.Fatalf("parse: %d %v", len(rows), err)
	}
	if rows[0]["role"] != "user" || rows[1]["role"] != "assistant" {
		t.Fatalf("question must come first, got %s then %s", rows[0]["role"], rows[1]["role"])
	}
	if rows[0]["time"] != rows[1]["time"] {
		t.Fatalf("stored time stays whole seconds: %s vs %s", rows[0]["time"], rows[1]["time"])
	}
}
