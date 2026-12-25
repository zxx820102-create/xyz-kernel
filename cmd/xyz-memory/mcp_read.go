package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const mcpReadTool = "xyz_memory_read"

// Bounds on the text of one answer, in characters: a chat holds replies of tens
// of thousands, and ten of those would push everything else out of the AI's view
// (some clients refuse such an answer altogether).
const (
	mcpEntryWhole  = 1200 // an entry up to this long is given whole in a search
	mcpEntryAround = 450  // of a longer one: this much on each side of what matched
	mcpReadPerCall = 6000
)

// It reaches nothing a search has not: what stands before and after an entry
// stays with the person (terminal and Studio), as it always did.
const mcpReadDescription = "Read in full an entry that a search in this conversation showed as PART, by its id. At most 6000 characters at a time; pass offset to go on."

func mcpReadDefinition() map[string]any {
	return map[string]any{
		"name": mcpReadTool, "description": mcpReadDescription, "annotations": mcpReadOnly,
		"inputSchema": map[string]any{
			"type": "object", "required": []string{"id"},
			"properties": map[string]any{
				"id":     map[string]any{"type": "string"},
				"offset": map[string]any{"type": "integer", "minimum": 0},
			},
		},
	}
}

// mcpPassage is what a search gives of an entry: all of a short one, else the
// densest place the query matched. The note goes into the brackets, where no
// stored text can write it.
func mcpPassage(text, query string) (passage, note string) {
	n := utf8.RuneCountInString(text)
	if n <= mcpEntryWhole {
		return text, ""
	}
	spans, _ := buildSnippet(text, topicOf(query), mcpEntryAround)
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.T)
	}
	passage = b.String()
	if utf8.RuneCountInString(passage) > mcpEntryWhole {
		passage = string([]rune(passage)[:mcpEntryWhole]) + "…"
	}
	return passage, fmt.Sprintf(" | PART of %d characters", n)
}

func mcpEntryLine(snap *vaultSnapshot, id, note, text string, fullID bool) string {
	r, shown := snap.byID[id], id
	if !fullID {
		shown = id[:shortIDLen]
	}
	return fmt.Sprintf("- [%s | %s | %s | %s%s%s] %s\n", r["source"], r["role"], shown, mcpWhen(snap, id), mcpStanding(snap, id), note, mcpOneEntry.Replace(text))
}

func handleMCPRead(sess *mcpSession, dir string, key [32]byte, id any, raw json.RawMessage) mcpResponse {
	var call struct {
		Arguments struct {
			ID     string `json:"id"`
			Offset int    `json:"offset"`
		} `json:"arguments"`
	}
	if json.Unmarshal(raw, &call) != nil || call.Arguments.Offset < 0 {
		return mcpErrorResp(id, mcpErrInvalidParams, "invalid params")
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error())
	}
	found, err := resolveIDs(snap, []string{call.Arguments.ID})
	if err != nil || !sess.seen[found[0]] {
		return mcpToolRefusal(id, "Only an entry that a search in this conversation returned can be read. Search for it, then copy its id.")
	}
	at := found[0]
	text := []rune(snap.byID[at]["text"])
	from := min(call.Arguments.Offset, len(text))
	to := min(from+mcpReadPerCall, len(text))
	out := mcpEntryLine(snap, at, fmt.Sprintf(" | characters %d-%d of %d", from, to, len(text)), string(text[from:to]), mcpForgetEnabled())
	if to < len(text) {
		out += fmt.Sprintf("(more: call %s again with offset=%d)\n", mcpReadTool, to)
	}
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": out}}}}
}
