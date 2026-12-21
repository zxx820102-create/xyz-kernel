package contract

import (
	"reflect"
	"testing"
)

func TestCheckArchiveRangeRefusesSilentClamp(t *testing.T) {
	shortCopy := ArchiveRef{ArchiveID: "short-export", SourceSHA256: "aaa", TotalLines: 8425}
	rc, err := CheckArchiveRange(shortCopy, 22109, 22112)
	if err != nil {
		t.Fatalf("CheckArchiveRange short: %v", err)
	}
	if rc.Status != RangeTruncated || rc.MissingFromLine != 8426 || rc.AvailableLines != 8425 {
		t.Fatalf("expected RangeTruncated at 8426, got %+v", rc)
	}

	longCopy := ArchiveRef{ArchiveID: "full-export", SourceSHA256: "bbb", TotalLines: 22112}
	rc2, err := CheckArchiveRange(longCopy, 22109, 22112)
	if err != nil {
		t.Fatalf("CheckArchiveRange long: %v", err)
	}
	if rc2.Status != RangeCovered || rc2.MissingFromLine != 0 {
		t.Fatalf("expected RangeCovered, got %+v", rc2)
	}
}

func TestResolveContinuityFourStates(t *testing.T) {
	oldCopy := ArchiveRevision{
		Archive:  ArchiveRef{ArchiveID: "copy-short", SourceSHA256: "111", TotalLines: 8425},
		Seq:      1,
		Readable: true,
		Facts:    map[string]string{"place": "North Gate", "time": "09:00"},
	}

	// 1. Only old/truncated copy while newer reference exists -> needs_confirmation.
	v1, err := ResolveContinuity(ContinuityRequest{
		ConversationID:    "saturday-tree",
		HasNewerReference: true,
		Revisions:         []ArchiveRevision{oldCopy},
	})
	if err != nil || v1.Status != ContinuityNeedsConfirmation {
		t.Fatalf("state 1 want needs_confirmation, got %+v err=%v", v1, err)
	}

	// 2. Latest readable correction -> confirmed with 10:00, North Gate.
	correction := ArchiveRevision{
		Archive:  ArchiveRef{ArchiveID: "copy-full", SourceSHA256: "222", TotalLines: 22112},
		Seq:      2,
		Readable: true,
		Facts:    map[string]string{"time": "10:00"},
	}
	v2, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "saturday-tree",
		RequestedStart: 22109,
		RequestedEnd:   22112,
		Revisions:      []ArchiveRevision{oldCopy, correction},
	})
	if err != nil || v2.Status != ContinuityConfirmed {
		t.Fatalf("state 2 want confirmed, got %+v err=%v", v2, err)
	}
	if v2.ConfirmedFacts["time"] != "10:00" || v2.ConfirmedFacts["place"] != "North Gate" {
		t.Fatalf("state 2 merged facts wrong: %+v", v2.ConfirmedFacts)
	}
	if v2.Range == nil || v2.Range.Status != RangeCovered {
		t.Fatalf("state 2 range should be covered: %+v", v2.Range)
	}

	// 3. Correction exists but unreadable -> needs_recheck, keeps unchanged place.
	unreadable := ArchiveRevision{
		Archive:       ArchiveRef{ArchiveID: "copy-corrupt", SourceSHA256: "333", TotalLines: 22112},
		Seq:           2,
		Readable:      false,
		PendingFields: []string{"time", "time"},
	}
	v3, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "saturday-tree",
		Revisions:      []ArchiveRevision{oldCopy, unreadable},
	})
	if err != nil || v3.Status != ContinuityNeedsRecheck {
		t.Fatalf("state 3 want needs_recheck, got %+v err=%v", v3, err)
	}
	if v3.ConfirmedFacts["place"] != "North Gate" || !reflect.DeepEqual(v3.RecheckFields, []string{"time"}) {
		t.Fatalf("state 3 facts/recheck wrong: %+v", v3)
	}
	if _, ok := v3.ConfirmedFacts["time"]; ok {
		t.Fatalf("state 3 must not list the disputed field as confirmed: %+v", v3.ConfirmedFacts)
	}

	// 4. Owner cancelled -> cancelled even if older archive is re-supplied.
	cancelled := ArchiveRevision{
		Archive:   ArchiveRef{ArchiveID: "copy-cancel", SourceSHA256: "444", TotalLines: 22200},
		Seq:       3,
		Readable:  true,
		Cancelled: true,
	}
	v4, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "saturday-tree",
		Revisions:      []ArchiveRevision{cancelled, oldCopy},
	})
	if err != nil || v4.Status != ContinuityCancelled {
		t.Fatalf("state 4 want cancelled, got %+v err=%v", v4, err)
	}
}

// When every known fact is disputed, nothing is listed as confirmed.
func TestResolveContinuityRecheckAllDisputedLeavesNoConfirmed(t *testing.T) {
	v, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "c-all",
		Revisions: []ArchiveRevision{
			{Archive: ArchiveRef{ArchiveID: "o", TotalLines: 5}, Seq: 1, Readable: true, Facts: map[string]string{"time": "09:00"}},
			{Archive: ArchiveRef{ArchiveID: "n", TotalLines: 6}, Seq: 2, Readable: false, PendingFields: []string{"time"}},
		},
	})
	if err != nil || v.Status != ContinuityNeedsRecheck || v.ConfirmedFacts != nil {
		t.Fatalf("want needs_recheck with no confirmed facts, got %+v err=%v", v, err)
	}
}

// A cancel in the middle still wins when a later readable copy carries new facts.
func TestResolveContinuityCancelInMiddleStaysCancelled(t *testing.T) {
	mk := func(id string, seq int, cancelled bool, facts map[string]string) ArchiveRevision {
		return ArchiveRevision{
			Archive:   ArchiveRef{ArchiveID: id, TotalLines: 10 + seq},
			Seq:       seq,
			Readable:  true,
			Cancelled: cancelled,
			Facts:     facts,
		}
	}
	v, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "c-mid",
		Revisions: []ArchiveRevision{
			mk("r1", 1, false, map[string]string{"a": "1"}),
			mk("r2", 2, true, nil),
			mk("r3", 3, false, map[string]string{"a": "2"}),
		},
	})
	if err != nil || v.Status != ContinuityCancelled {
		t.Fatalf("cancel in the middle want cancelled, got %+v err=%v", v, err)
	}
	if v.WinningArchive == nil || v.WinningArchive.ArchiveID != "r2" {
		t.Fatalf("cancelled verdict should point at the cancelling copy r2: %+v", v.WinningArchive)
	}
}

func TestResolveContinuityRejectsTruncatedRange(t *testing.T) {
	shortOnly := ArchiveRevision{
		Archive:  ArchiveRef{ArchiveID: "short-8425", SourceSHA256: "aaa", TotalLines: 8425},
		Seq:      1,
		Readable: true,
		Facts:    map[string]string{"place": "North Gate"},
	}
	v, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "conv-range",
		RequestedStart: 22109,
		RequestedEnd:   22112,
		Revisions:      []ArchiveRevision{shortOnly},
	})
	if err != nil || v.Status != ContinuityNeedsConfirmation {
		t.Fatalf("truncated range must require confirmation, got %+v err=%v", v, err)
	}
	if v.Range == nil || v.Range.Status != RangeTruncated || v.Range.MissingFromLine != 8426 {
		t.Fatalf("expected truncated range details, got %+v", v.Range)
	}
}

func TestParseContinuityRequestValidation(t *testing.T) {
	if _, err := ParseContinuityRequest([]byte(`{"conversation_id":"","revisions":[]}`)); err == nil {
		t.Fatal("expected error for empty conversation_id")
	}
	if _, err := ParseContinuityRequest([]byte(`{"conversation_id":"c1","unknown":1,"revisions":[]}`)); err == nil {
		t.Fatal("expected error for unknown field")
	}
	raw := `{"conversation_id":"c1","revisions":[{"archive":{"archive_id":"a1","source_sha256":"s1","total_lines":10},"seq":1,"readable":true,"facts":{"k":"v"}}]}`
	req, err := ParseContinuityRequest([]byte(raw))
	if err != nil || req.ConversationID != "c1" {
		t.Fatalf("valid parse failed: %v", err)
	}
}

func TestContinuityEdgeBranchesAndTieBreak(t *testing.T) {
	if _, err := CheckArchiveRange(ArchiveRef{TotalLines: 10}, 1, 2); err == nil {
		t.Fatal("expected error for empty archive_id")
	}
	if _, err := CheckArchiveRange(ArchiveRef{ArchiveID: "a", TotalLines: 0}, 1, 2); err == nil {
		t.Fatal("expected error for total_lines < 1")
	}
	if _, err := CheckArchiveRange(ArchiveRef{ArchiveID: "a", TotalLines: 10}, 5, 2); err == nil {
		t.Fatal("expected error for end < start")
	}
	if _, err := ParseContinuityRequest(nil); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if _, err := ParseContinuityRequest([]byte(`{"conversation_id":"c1","revisions":[]}`)); err == nil {
		t.Fatal("expected error for empty revisions")
	}
	if _, err := ResolveContinuity(ContinuityRequest{}); err == nil {
		t.Fatal("expected error for empty request")
	}
	// Invalid range propagated through ResolveContinuity + empty facts + tie-breakers.
	rA := ArchiveRevision{Archive: ArchiveRef{ArchiveID: "b", TotalLines: 10}, Seq: 1, Readable: true}
	rB := ArchiveRevision{Archive: ArchiveRef{ArchiveID: "a", TotalLines: 10}, Seq: 1, Readable: true}
	rC := ArchiveRevision{Archive: ArchiveRef{ArchiveID: "c", TotalLines: 20}, Seq: 1, Readable: true}
	if _, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "tie",
		RequestedStart: 5,
		RequestedEnd:   2,
		Revisions:      []ArchiveRevision{rC, rA, rB},
	}); err == nil {
		t.Fatal("expected invalid range error")
	}
	v, err := ResolveContinuity(ContinuityRequest{
		ConversationID: "tie",
		Revisions:      []ArchiveRevision{rA, rB, rC},
	})
	if err != nil || v.Status != ContinuityConfirmed || v.WinningArchive.ArchiveID != "c" || v.ConfirmedFacts != nil {
		t.Fatalf("unexpected tie-break verdict: %+v err=%v", v, err)
	}
	// uniqueSorted skips empty strings and handles nil.
	if got := uniqueSorted([]string{"", "b", "a", "a"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("uniqueSorted wrong: %v", got)
	}
}
