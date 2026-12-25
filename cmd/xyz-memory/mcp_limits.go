package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Bounds on what one MCP connection (one stdio process) can read, so an AI
// cannot pull the whole vault by repeating searches. Restarting the process
// starts a new budget; the person reads everything in Studio.
const (
	mcpQueryMinRunes      = 2
	mcpSearchMaxPerCall   = 10
	mcpSessionMaxDistinct = 100
)

type mcpSession struct {
	seen        map[string]bool // record IDs already returned in this connection
	maxDistinct int
	proposed    int // sentences handed over in this connection
	opened      time.Time
}

func newMCPSession() *mcpSession {
	return &mcpSession{seen: map[string]bool{}, maxDistinct: mcpSessionMaxDistinct}
}

// Candidate wording (候选措辞).
const mcpShortQueryText = "搜索词太短：请至少输入 2 个字。空的或只有 1 个字的搜索会把库里的记忆成批交给 AI，所以这里不接受，什么都没返回。 / Query too short: use at least 2 characters. Empty or 1-character searches would hand memories to the AI in bulk, so they are refused. Nothing was returned."

func mcpBudgetText(seen, limit int) string {
	return fmt.Sprintf("这次连接里 AI 已经读到 %d 条不同的记忆，上限是 %d 条，这次什么都没返回。要看更多，请你本人在这台电脑上打开 Studio（运行 xyz-memory start）查看。 / In this connection the AI has already read %d different memories; the limit is %d, so nothing was returned. To see more, open Studio on this computer yourself (run xyz-memory start).", seen, limit, seen, limit)
}

// mcpQueryTooShort counts characters, not bytes, so 「妈妈」 passes and "0" does not.
func mcpQueryTooShort(query string) bool {
	return utf8.RuneCountInString(strings.TrimSpace(query)) < mcpQueryMinRunes
}

func mcpClampLimit(limit int) int {
	if limit <= 0 || limit > mcpSearchMaxPerCall {
		return mcpSearchMaxPerCall
	}
	return limit
}

// admit reports whether returning these IDs keeps the connection within its
// budget, and records them if so. IDs already returned cost nothing.
func (s *mcpSession) admit(ids []string) bool {
	fresh := 0
	for _, id := range ids {
		if !s.seen[id] {
			fresh++
		}
	}
	if len(s.seen)+fresh > s.maxDistinct {
		return false
	}
	for _, id := range ids {
		s.seen[id] = true
	}
	return true
}

// mcpToolRefusal reports a refusal inside the tool result so the AI reads it
// and can pass it on to the person.
func mcpToolRefusal(id any, text string) mcpResponse {
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": text}}}}
}

func mcpRefused(resp mcpResponse) bool {
	res, ok := resp.Result.(map[string]any)
	return ok && res["isError"] == true
}
