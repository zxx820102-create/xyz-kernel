package main

import (
	"fmt"
	"strings"
	"time"
)

// What the AI is told about this memory. Matching is by words, so the AI, which
// knows synonyms, supplies them; the vault stays a plain offline word index.
// Candidate wording (候选措辞).
const (
	mcpInstructions = "This is the person's own memory, kept on their computer. Search it before you answer about their past decisions, preferences or ongoing work. " +
		mcpQueryHow + " " + mcpDatesHow + " " +
		"You cannot write to this memory, so never say you have saved or remembered something. When the person says something worth keeping, offer them one line to run themselves: xyz-memory remember \"...\" (or the note box in Studio)."
	mcpQueryHow = "Matching is by words, not meaning, and any one word is enough: put the person's question and several synonyms or everyday wordings they may have used into one query, separated by spaces."
	mcpDatesHow = "Each entry says when it was written, or only when it was saved here (it may have been said earlier). When entries disagree, the later one is current; tell the person its date."

	mcpZeroHint  = "0 matches means these words were not found, not that it was never said. Search again with synonyms and everyday wordings before you say so.\n"
	mcpEmptyHint = "This memory is empty: nothing has been saved or imported yet, so do not search again. The person can add something by running: xyz-memory start\n"
	mcpLimitHint = "(limit reached; more entries may match)\n"
)

// mcpReadOnly marks every tool. Left out, the MCP spec's defaults apply: a client
// must assume the tool changes things and may be destructive.
var mcpReadOnly = map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}

// mcpWhen labels one entry with its time on this computer's clock. A note has
// no writing time of its own, only the time it was saved.
func mcpWhen(snap *vaultSnapshot, id string) string {
	t, ok := snap.timeOf(id)
	if !ok {
		return "time unknown"
	}
	word := "saved"
	if r := snap.byID[id]; r["time"] != "" && r["role"] != "note" {
		word = "written"
	}
	return word + " " + t.In(searchLoc).Format(time.DateTime)
}

func handleMCPSearch(sess *mcpSession, dir string, key [32]byte, id any, query, source string, limit int) mcpResponse {
	if mcpQueryTooShort(query) {
		return mcpToolRefusal(id, mcpShortQueryText)
	}
	limit = mcpClampLimit(limit)
	res, err := searchVaultDir(dir, key, query, source, limit)
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error())
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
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
		fmt.Fprintf(&b, "- [%s | %s | %s | %s] %s\n", m.Source, m.Role, recordID, mcpWhen(snap, m.ID), m.Text)
	}
	switch {
	case res.Total == 0:
		b.WriteString(mcpEmptyHint)
	case len(res.Matches) == 0:
		b.WriteString(mcpZeroHint)
	case len(res.Matches) == limit:
		b.WriteString(mcpLimitHint)
	}
	b.WriteString(res.aiNotice())
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": b.String()}}}}
}
