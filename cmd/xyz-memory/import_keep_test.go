package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// 自造的 ChatGPT 导出（conversations.json）：两段对话，消息带 create_time（Unix 秒），
// 节点 ID 故意排成与时间相反的字典序，用来看整理后是否按时间走。
func chatgptFixture(t testing.TB) []byte {
	t.Helper()
	ts := func(y int, m time.Month, d, h, mi int) float64 {
		return float64(time.Date(y, m, d, h, mi, 0, 0, time.UTC).Unix()) + 0.25
	}
	msg := func(role, text string, ct any) map[string]any {
		return map[string]any{"message": map[string]any{
			"author":      map[string]any{"role": role},
			"create_time": ct,
			"content":     map[string]any{"content_type": "text", "parts": []any{text}},
		}}
	}
	convs := []any{
		map[string]any{
			"title": "搬家清单", "conversation_id": "conv-aaa-111", "create_time": ts(2026, 6, 15, 8, 0),
			"mapping": map[string]any{
				"z-root": map[string]any{"message": nil},
				"y-1":    msg("user", "搬家前要订搬家公司吗", ts(2026, 6, 15, 8, 30)),
				"x-2":    msg("assistant", "建议提前两周订", ts(2026, 6, 15, 8, 31)),
				"w-3":    msg("system", "系统提示不入库", ts(2026, 6, 15, 8, 29)),
			},
		},
		map[string]any{
			"title": nil, "id": "conv-bbb-222",
			"mapping": map[string]any{
				"n1": msg("user", "没有时间的一句", nil),
			},
		},
	}
	raw, err := json.Marshal(convs)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func byText(rows []record, sub string) record {
	for _, r := range rows {
		if strings.Contains(r["text"], sub) {
			return r
		}
	}
	return nil
}

func TestChatGPTImportKeepsTimeTitleConversation(t *testing.T) {
	rows, err := parseDirectInput("text", "conversations.json", chatgptFixture(t))
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	a := byText(rows, "搬家公司")
	if a["time"] != "2026-06-15T08:30:00Z" || a["title"] != "搬家清单" || a["conv"] != "conv-aaa-111" {
		t.Fatalf("user row lost its time/title/conversation: %v", a)
	}
	if b := byText(rows, "提前两周"); b["time"] != "2026-06-15T08:31:00Z" || b["conv"] != "conv-aaa-111" {
		t.Fatalf("assistant row: %v", b)
	}
	// 记录里没有的就不写、不猜：没有 create_time 的不给时间，没有标题的不给标题。
	c := byText(rows, "没有时间")
	if _, ok := c["time"]; ok {
		t.Fatalf("a missing create_time must stay missing, got %v", c)
	}
	if _, ok := c["title"]; ok || c["conv"] != "conv-bbb-222" {
		t.Fatalf("second conversation: %v", c)
	}
	// 同一段对话里按时间先后排，不按节点 ID 字典序。
	if !(strings.Contains(rows[0]["text"], "搬家公司") && strings.Contains(rows[1]["text"], "提前两周")) {
		t.Fatalf("conversation order is not chronological: %q then %q", rows[0]["text"], rows[1]["text"])
	}
	for _, r := range rows {
		if !r.valid() {
			t.Fatalf("parsed row is not a valid record: %v", r)
		}
	}
}

func TestClaudeImportKeepsTimeTitleConversation(t *testing.T) {
	raw := []byte(`[{"uuid":"c-1","name":"周末计划","chat_messages":[{"sender":"human","text":"周末去哪","created_at":"2026-05-02T10:00:00.123456+00:00"},{"sender":"assistant","text":"去海边","created_at":"2026-05-02T18:00:05+08:00"}]}]`)
	rows, err := parseDirectInput("text", "claude.json", raw)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	if rows[0]["time"] != "2026-05-02T10:00:00Z" || rows[0]["title"] != "周末计划" || rows[0]["conv"] != "c-1" {
		t.Fatalf("human row: %v", rows[0])
	}
	if rows[1]["time"] != "2026-05-02T10:00:05Z" {
		t.Fatalf("offset times must be written in UTC: %v", rows[1])
	}
}

// 新字段只准固定的三个键、值要合规；旧的六键记录照常可读；陌生的键照旧拒收。
func TestRecordOptionalFieldsAreStrict(t *testing.T) {
	base := makeRecord("chatgpt", zeroSHA, "cg:0:n", "user", "你好")
	roundtrip := func(r record) error {
		raw, err := encodeRows([]record{r})
		if err != nil {
			return err
		}
		_, err = decode(raw)
		return err
	}
	if err := roundtrip(base); err != nil {
		t.Fatalf("old six-field record must still decode: %v", err)
	}
	good := makeRecord("chatgpt", zeroSHA, "cg:0:n", "user", "你好")
	good["time"], good["title"], good["conv"] = "2026-06-15T08:30:00Z", "标题", "conv-1"
	raw, err := encodeRows([]record{good})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decode(raw)
	if err != nil || len(rows) != 1 || rows[0]["time"] != "2026-06-15T08:30:00Z" || rows[0]["title"] != "标题" {
		t.Fatalf("optional fields did not survive a round trip: %v %v", rows, err)
	}
	for name, mut := range map[string]func(record){
		"bad time":      func(r record) { r["time"] = "yesterday" },
		"local offset":  func(r record) { r["time"] = "2026-06-15T08:30:00+08:00" },
		"far future":    func(r record) { r["time"] = "2999-01-01T00:00:00Z" },
		"bad conv":      func(r record) { r["conv"] = "has space/../" },
		"huge title":    func(r record) { r["title"] = strings.Repeat("长", 400) },
		"unknown field": func(r record) { r["author"] = "x" },
	} {
		r := makeRecord("chatgpt", zeroSHA, "cg:0:n", "user", "你好")
		mut(r)
		if err := roundtrip(r); err == nil {
			t.Errorf("%s: want rejection", name)
		}
	}
}
