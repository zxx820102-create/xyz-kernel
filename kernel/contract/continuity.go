package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ContinuityStatus represents the four deterministic handoff outcomes when
// reconciling multiple archive copies or revisions of the same conversation.
type ContinuityStatus string

const (
	ContinuityConfirmed         ContinuityStatus = "confirmed"
	ContinuityNeedsConfirmation ContinuityStatus = "needs_confirmation"
	ContinuityNeedsRecheck      ContinuityStatus = "needs_recheck"
	ContinuityCancelled         ContinuityStatus = "cancelled"
)

// RangeStatus reports whether a requested line range is genuinely covered by an
// archive copy instead of silently clamping to the archive's final line.
type RangeStatus string

const (
	RangeCovered   RangeStatus = "covered"
	RangeTruncated RangeStatus = "truncated"
)

// ArchiveRef identifies a specific archive file snapshot and its exact length.
type ArchiveRef struct {
	ArchiveID    string `json:"archive_id"`
	SourceSHA256 string `json:"source_sha256"`
	TotalLines   int    `json:"total_lines"`
}

// RangeCheck is the explicit verdict of checking [StartLine, EndLine] against an ArchiveRef.
type RangeCheck struct {
	ArchiveID       string      `json:"archive_id"`
	Status          RangeStatus `json:"status"`
	RequestedStart  int         `json:"requested_start"`
	RequestedEnd    int         `json:"requested_end"`
	AvailableLines  int         `json:"available_lines"`
	MissingFromLine int         `json:"missing_from_line,omitempty"`
}

// ArchiveRevision represents one observed revision of a conversation/decision.
type ArchiveRevision struct {
	Archive       ArchiveRef        `json:"archive"`
	Seq           int               `json:"seq"`
	Readable      bool              `json:"readable"`
	Cancelled     bool              `json:"cancelled,omitempty"`
	Facts         map[string]string `json:"facts,omitempty"`
	PendingFields []string          `json:"pending_fields,omitempty"`
}

// ContinuityRequest describes the known archive revisions for a single
// conversation and an optional target line range to verify before acting.
type ContinuityRequest struct {
	ConversationID string `json:"conversation_id"`
	RequestedStart int    `json:"requested_start,omitempty"`
	RequestedEnd   int    `json:"requested_end,omitempty"`
	// HasNewerReference is set by the caller; the resolver does not detect it.
	HasNewerReference bool              `json:"has_newer_reference,omitempty"`
	Revisions         []ArchiveRevision `json:"revisions"`
}

// ContinuityVerdict is the pure, advisory-only resolution of a ContinuityRequest.
type ContinuityVerdict struct {
	ConversationID string            `json:"conversation_id"`
	Status         ContinuityStatus  `json:"status"`
	WinningArchive *ArchiveRef       `json:"winning_archive,omitempty"`
	ConfirmedFacts map[string]string `json:"confirmed_facts,omitempty"`
	RecheckFields  []string          `json:"recheck_fields,omitempty"`
	Range          *RangeCheck       `json:"range,omitempty"`
	Reason         string            `json:"reason"`
}

// CheckArchiveRange verifies that [startLine, endLine] lies completely inside
// archive.TotalLines. It never silently clamps endLine to TotalLines.
func CheckArchiveRange(archive ArchiveRef, startLine, endLine int) (RangeCheck, error) {
	if strings.TrimSpace(archive.ArchiveID) == "" {
		return RangeCheck{}, errors.New("archive_id is required")
	}
	if archive.TotalLines < 1 {
		return RangeCheck{}, errors.New("total_lines must be >= 1")
	}
	if startLine < 1 || endLine < startLine {
		return RangeCheck{}, errors.New("invalid line range")
	}
	rc := RangeCheck{
		ArchiveID:      archive.ArchiveID,
		Status:         RangeCovered,
		RequestedStart: startLine,
		RequestedEnd:   endLine,
		AvailableLines: archive.TotalLines,
	}
	if endLine > archive.TotalLines {
		rc.Status = RangeTruncated
		rc.MissingFromLine = archive.TotalLines + 1
	}
	return rc, nil
}

// ParseContinuityRequest strictly decodes a ContinuityRequest JSON payload.
func ParseContinuityRequest(raw []byte) (ContinuityRequest, error) {
	if len(raw) == 0 || len(raw) > MaxBytes {
		return ContinuityRequest{}, fmt.Errorf("continuity request size out of bounds (max %d)", MaxBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var req ContinuityRequest
	if err := dec.Decode(&req); err != nil {
		return ContinuityRequest{}, err
	}
	if strings.TrimSpace(req.ConversationID) == "" {
		return ContinuityRequest{}, errors.New("conversation_id is required")
	}
	if len(req.Revisions) == 0 {
		return ContinuityRequest{}, errors.New("at least one revision is required")
	}
	return req, nil
}

// ResolveContinuity reconciles multiple archive revisions of the same
// conversation without silently falling back to truncated or cancelled copies.
func ResolveContinuity(req ContinuityRequest) (ContinuityVerdict, error) {
	if strings.TrimSpace(req.ConversationID) == "" || len(req.Revisions) == 0 {
		return ContinuityVerdict{}, errors.New("conversation_id and revisions are required")
	}
	sorted := sortedRevisions(req.Revisions)
	if cancelled, ok := findCancelledRevision(sorted); ok {
		ref := cancelled.Archive
		return ContinuityVerdict{
			ConversationID: req.ConversationID,
			Status:         ContinuityCancelled,
			WinningArchive: &ref,
			Reason:         "owner cancelled this decision; stop and never resurrect from older archive copies",
		}, nil
	}
	latest := sorted[len(sorted)-1]
	baseFacts := latestReadableFacts(sorted)
	if !latest.Readable {
		recheck := uniqueSorted(latest.PendingFields)
		ref := latest.Archive
		return ContinuityVerdict{
			ConversationID: req.ConversationID,
			Status:         ContinuityNeedsRecheck,
			WinningArchive: &ref,
			ConfirmedFacts: withoutKeys(baseFacts, recheck),
			RecheckFields:  recheck,
			Reason:         "newer correction is unreadable; keep only facts it does not dispute, recheck the disputed fields",
		}, nil
	}
	var rcPtr *RangeCheck
	if req.RequestedStart > 0 || req.RequestedEnd > 0 {
		rc, err := CheckArchiveRange(latest.Archive, req.RequestedStart, req.RequestedEnd)
		if err != nil {
			return ContinuityVerdict{}, err
		}
		rcPtr = &rc
		if rc.Status == RangeTruncated {
			ref := latest.Archive
			return ContinuityVerdict{
				ConversationID: req.ConversationID,
				Status:         ContinuityNeedsConfirmation,
				WinningArchive: &ref,
				ConfirmedFacts: baseFacts,
				RecheckFields:  uniqueSorted(latest.PendingFields),
				Range:          rcPtr,
				Reason:         "archive copy is shorter than requested range; refusing silent last-line clamp",
			}, nil
		}
	}
	ref := latest.Archive
	if req.HasNewerReference {
		return ContinuityVerdict{
			ConversationID: req.ConversationID,
			Status:         ContinuityNeedsConfirmation,
			WinningArchive: &ref,
			ConfirmedFacts: baseFacts,
			RecheckFields:  uniqueSorted(latest.PendingFields),
			Range:          rcPtr,
			Reason:         "only an older archive copy is loaded while a newer reference exists; confirm before acting",
		}, nil
	}
	return ContinuityVerdict{
		ConversationID: req.ConversationID,
		Status:         ContinuityConfirmed,
		WinningArchive: &ref,
		ConfirmedFacts: baseFacts,
		Range:          rcPtr,
		Reason:         "latest readable archive revision verified",
	}, nil
}

func sortedRevisions(in []ArchiveRevision) []ArchiveRevision {
	out := make([]ArchiveRevision, len(in))
	copy(out, in)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		if out[i].Archive.TotalLines != out[j].Archive.TotalLines {
			return out[i].Archive.TotalLines < out[j].Archive.TotalLines
		}
		return out[i].Archive.ArchiveID < out[j].Archive.ArchiveID
	})
	return out
}

func findCancelledRevision(sorted []ArchiveRevision) (ArchiveRevision, bool) {
	for i := len(sorted) - 1; i >= 0; i-- {
		if sorted[i].Readable && sorted[i].Cancelled {
			return sorted[i], true
		}
	}
	return ArchiveRevision{}, false
}

func latestReadableFacts(sorted []ArchiveRevision) map[string]string {
	merged := make(map[string]string)
	for _, rev := range sorted {
		if !rev.Readable {
			continue
		}
		for k, v := range rev.Facts {
			merged[k] = v
		}
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

// withoutKeys returns a copy of facts without the given keys (nil when nothing is left).
func withoutKeys(facts map[string]string, drop []string) map[string]string {
	out := make(map[string]string, len(facts))
	for k, v := range facts {
		out[k] = v
	}
	for _, k := range drop {
		delete(out, k)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func uniqueSorted(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	var out []string
	for _, s := range items {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
