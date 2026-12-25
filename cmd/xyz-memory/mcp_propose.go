package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const mcpProposeTool = "xyz_memory_propose"

// mcpSessionMaxProposals bounds how much one connection can put in front of the person.
const mcpSessionMaxProposals = 10

// Candidate wording (候选措辞).
const (
	mcpProposeDescription = "Hand the person one sentence to keep. Nothing is saved: it waits in " + mcpStudio + " until the person reads it there, edits it if they like, and presses Keep or No. " +
		mcpProposeWhen + " Only what the person said, never your own guess. " +
		mcpSentenceHow + " For a change, first search for the earlier entry and pass its id in replaces: from then on, a search that finds the old entry shows the new one first."
	mcpSentenceHow = "Write one complete sentence in the person's own language and everyday words: name the subject, what it was before and what it is now (\"The October holiday was going to be Yunnan; it is now Qingdao, house booked\"), so that a later search for either one finds it."

	mcpProposeEmpty   = "Nothing was handed over: write one complete sentence of 4 to 600 characters."
	mcpProposeRefs    = "Nothing was handed over: replaces takes at most 5 ids, each the id shown in a search result (at least 12 characters). Search for the earlier entry again and copy its id, or leave replaces out."
	mcpProposeFull    = "Nothing was handed over: 20 sentences are already waiting. Ask the person to go through them in " + mcpStudio + " first."
	mcpProposeEnough  = "Nothing was handed over: this connection has already handed over 10 sentences. Ask the person to go through them first."
	mcpProposeWaiting = "Not saved yet. This sentence now waits in " + mcpStudio + " for the person to press Keep (%d waiting):\n    %s\nShow the person this sentence and tell them where it waits; offer to open it for them with " + mcpOpenTool + ". Never say you have saved or remembered it."
)

// mcpHandsOver: the tool adds a waiting sentence; it never changes or removes a memory.
var mcpHandsOver = map[string]bool{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}

func mcpProposeDefinition() map[string]any {
	return map[string]any{
		"name": mcpProposeTool, "description": mcpProposeDescription, "annotations": mcpHandsOver,
		"inputSchema": map[string]any{
			"type": "object", "required": []string{"sentence"},
			"properties": map[string]any{
				"sentence": map[string]any{"type": "string", "maxLength": maxProposalLen},
				"replaces": map[string]any{"type": "array", "maxItems": maxProposalRefs, "items": map[string]any{"type": "string"}, "description": "ids of the earlier entries this sentence replaces, as shown in search results"},
			},
		},
	}
}

func handleMCPPropose(sess *mcpSession, dir string, key [32]byte, id any, raw json.RawMessage) mcpResponse {
	var call struct {
		Arguments struct {
			Sentence string   `json:"sentence"`
			Replaces []string `json:"replaces"`
		} `json:"arguments"`
	}
	if json.Unmarshal(raw, &call) != nil {
		return mcpErrorResp(id, mcpErrInvalidParams, "invalid params")
	}
	// One line: a sentence cannot bring its own "replaces" line along.
	text := strings.Join(strings.Fields(mcpOneEntry.Replace(seenByAll(call.Arguments.Sentence))), " ")
	if n := utf8.RuneCountInString(text); n < 4 || n > maxProposalLen || updateLine.MatchString(text) {
		return mcpToolRefusal(id, mcpProposeEmpty)
	}
	if sess.proposed >= mcpSessionMaxProposals {
		return mcpToolRefusal(id, mcpProposeEnough)
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error())
	}
	replaces, err := resolveIDs(snap, call.Arguments.Replaces)
	if err != nil || len(call.Arguments.Replaces) > maxProposalRefs {
		return mcpToolRefusal(id, mcpProposeRefs)
	}
	waiting, err := addProposal(dir, key, text, snap.withWhatCountsNow(replaces))
	if errors.Is(err, errProposalFull) {
		return mcpToolRefusal(id, mcpProposeFull)
	}
	if err != nil {
		return mcpErrorResp(id, mcpErrServer, err.Error())
	}
	sess.proposed++
	return mcpResponse{JSONRPC: "2.0", ID: id, Result: map[string]any{"content": []map[string]string{{"type": "text", "text": fmt.Sprintf(mcpProposeWaiting, waiting, text)}}}}
}

// resolveIDs turns the ids an AI or the page names into full record IDs.
func resolveIDs(snap *vaultSnapshot, refs []string) ([]string, error) {
	out := []string{}
	for _, ref := range refs {
		if len(normalizeIDRef(ref)) < shortIDLen {
			return nil, errUnknown
		}
		id, err := snap.resolveID(snap.order, ref)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// withWhatCountsNow adds, for an entry that was replaced before, the one that
// counts now: a proposal about the old one is about that too. The person sees
// both ticked and may untick either.
func (s *vaultSnapshot) withWhatCountsNow(ids []string) []string {
	out := slices.Clone(ids)
	for _, id := range ids {
		if now := s.current(id); !slices.Contains(out, now) {
			out = append(out, now)
		}
	}
	return out
}

// seenByAll drops what a page does not show but a file would keep: control
// characters, bidi overrides, and invisible or private characters. The two
// joiners and the emoji variation mark stay, emoji and some scripts need them.
func seenByAll(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\u200d' && r != '\u200c' && r != '\ufe0f' &&
			unicode.In(r, unicode.Cf, unicode.Co, unicode.Cs, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) {
			return -1
		}
		return r
	}, termSafe(s, false))
}
