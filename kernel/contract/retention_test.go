package contract

import (
	"strings"
	"testing"
)

func TestRetentionRecordValidation(t *testing.T) {
	validCases := []RetentionRecord{
		{ID: "dna-1", Tier: TierL0NoExpiry, CreatedAtUnix: 100, Pinned: true, Bytes: 1024, Reason: "verified core invariant"},
		{ID: "dna-unpinned", Tier: TierL0NoExpiry, CreatedAtUnix: 100, Pinned: false, Bytes: 128, Reason: "unpinned record with no expiry set"},
		{ID: "work-1", Tier: TierL1Active, CreatedAtUnix: 100, ExpiresAtUnix: 200, Bytes: 512, Reason: "active branch state"},
		{ID: "handoff-1", Tier: TierL2Decay, CreatedAtUnix: 100, ExpiresAtUnix: 180, Bytes: 256, Reason: "temporary relay note"},
		{ID: "old-1", Tier: TierL2Decay, CreatedAtUnix: 100, SupersededBy: "dna-1", Bytes: 128, Reason: "replaced by newer truth"},
		{ID: "drop-1", Tier: TierL3Forget, CreatedAtUnix: 100, Bytes: 64, Reason: "user withdrew private note"},
	}
	for _, r := range validCases {
		if err := r.Validate(); err != nil {
			t.Fatalf("expected valid record %+v, got %v", r, err)
		}
	}

	invalidCases := []RetentionRecord{
		{Tier: TierL1Active, CreatedAtUnix: 100, Reason: "missing id"},
		{ID: "a", Tier: TierL1Active, CreatedAtUnix: 100},
		{ID: "a", Tier: TierL1Active, CreatedAtUnix: 0, Reason: "bad time"},
		{ID: "a", Tier: TierL1Active, CreatedAtUnix: 100, Bytes: -1, Reason: "negative bytes"},
		{ID: "a", Tier: TierL1Active, CreatedAtUnix: 100, ExpiresAtUnix: 100, Reason: "non-increasing expiry"},
		{ID: "a", Tier: TierL1Active, CreatedAtUnix: 100, SupersededBy: "a", Reason: "self supersede"},
		{ID: "a", Tier: TierL0NoExpiry, CreatedAtUnix: 100, ExpiresAtUnix: 200, Reason: "no-expiry tier cannot expire"},
		{ID: "a", Tier: TierL2Decay, CreatedAtUnix: 100, Reason: "decay without expiry or superseded_by"},
		{ID: "a", Tier: TierL3Forget, CreatedAtUnix: 100, Pinned: true, Reason: "forget candidate cannot be pinned"},
		{ID: "a", Tier: RetentionTier("L9_unknown"), CreatedAtUnix: 100, Reason: "bad tier"},
	}
	for _, r := range invalidCases {
		if err := r.Validate(); err == nil {
			t.Fatalf("expected error for invalid record %+v", r)
		}
	}
}

func TestEvaluateRetentionAndValidateBytes(t *testing.T) {
	recs := []RetentionRecord{
		{ID: "dna-1", Tier: TierL0NoExpiry, CreatedAtUnix: 100, Pinned: true, Bytes: 1000, Reason: "core invariant (no expiry set)"},
		{ID: "dna-old", Tier: TierL0NoExpiry, CreatedAtUnix: 100, SupersededBy: "dna-1", Bytes: 200, Reason: "superseded core"},
		{ID: "hot-1", Tier: TierL1Active, CreatedAtUnix: 100, ExpiresAtUnix: 500, Bytes: 300, Reason: "active work"},
		{ID: "stale-1", Tier: TierL2Decay, CreatedAtUnix: 100, ExpiresAtUnix: 200, Bytes: 400, Reason: "expired handoff"},
		{ID: "forget-1", Tier: TierL3Forget, CreatedAtUnix: 100, Bytes: 500, Reason: "withdrawn secret"},
	}
	plan, err := EvaluateRetention(recs, 250)
	if err != nil {
		t.Fatalf("EvaluateRetention failed: %v", err)
	}
	if !plan.AdvisoryOnly || !strings.Contains(plan.Notice, "advisory only") {
		t.Fatalf("expected advisory-only plan notice, got %+v", plan)
	}
	if len(plan.KeepNoExpiry) != 1 || plan.KeepNoExpiry[0] != "dna-1" {
		t.Fatalf("unexpected KeepNoExpiry: %+v", plan.KeepNoExpiry)
	}
	if len(plan.KeepActive) != 1 || plan.KeepActive[0] != "hot-1" {
		t.Fatalf("unexpected KeepActive: %+v", plan.KeepActive)
	}
	if len(plan.ArchiveOrCompact) != 2 {
		t.Fatalf("unexpected ArchiveOrCompact: %+v", plan.ArchiveOrCompact)
	}
	if len(plan.CandidateForget) != 1 || plan.CandidateForget[0] != "forget-1" {
		t.Fatalf("unexpected CandidateForget: %+v", plan.CandidateForget)
	}
	if plan.RetainedBytes != 1300 || plan.ReclaimableBytes != 1100 {
		t.Fatalf("unexpected bytes: retained=%d reclaimable=%d", plan.RetainedBytes, plan.ReclaimableBytes)
	}

	if _, err := EvaluateRetention([]RetentionRecord{recs[0], recs[0]}, 250); err == nil {
		t.Fatal("expected error for duplicate retention id")
	}
	if _, err := EvaluateRetention([]RetentionRecord{{ID: "bad"}}, 250); err == nil {
		t.Fatal("expected error for invalid record in slice")
	}

	sum, err := ValidateBytes("retention", []byte(`{"id":"r1","tier":"L2_decay","created_at_unix":100,"expires_at_unix":200,"bytes":64,"reason":"ttl handoff"}`))
	if err != nil || !IsLowerHex64(sum) {
		t.Fatalf("ValidateBytes retention failed: sum=%q err=%v", sum, err)
	}
	if _, err := ValidateBytes("retention", []byte(`{"id":"r1","tier":"L2_decay","created_at_unix":100,"reason":"missing ttl"}`)); err == nil {
		t.Fatal("expected error for L2_decay without expiry or superseded_by")
	}
	if _, err := ValidateBytes("retention", []byte(`{"id":"r1","extra":1}`)); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

// TestPinnedSemantics fixes the documented meaning of Pinned across tiers:
// it only forbids L3_forget and never moves a record between buckets.
func TestPinnedSemantics(t *testing.T) {
	const now = 250
	cases := []struct {
		rec  RetentionRecord
		want string
	}{
		{RetentionRecord{ID: "l0-pin", Tier: TierL0NoExpiry, Pinned: true}, "keep_no_expiry"},
		{RetentionRecord{ID: "l0-free", Tier: TierL0NoExpiry}, "keep_no_expiry"},
		{RetentionRecord{ID: "l0-pin-sup", Tier: TierL0NoExpiry, Pinned: true, SupersededBy: "x"}, "archive_or_compact"},
		{RetentionRecord{ID: "l1-pin", Tier: TierL1Active, Pinned: true}, "keep_active"},
		{RetentionRecord{ID: "l1-pin-exp", Tier: TierL1Active, Pinned: true, ExpiresAtUnix: 200}, "archive_or_compact"},
		{RetentionRecord{ID: "l2-pin-live", Tier: TierL2Decay, Pinned: true, ExpiresAtUnix: 300}, "keep_active"},
		{RetentionRecord{ID: "l2-pin-exp", Tier: TierL2Decay, Pinned: true, ExpiresAtUnix: 200}, "archive_or_compact"},
		{RetentionRecord{ID: "l2-pin-sup", Tier: TierL2Decay, Pinned: true, SupersededBy: "x"}, "archive_or_compact"},
		{RetentionRecord{ID: "l3-free", Tier: TierL3Forget}, "candidate_forget"},
	}
	for _, tc := range cases {
		r := tc.rec
		r.CreatedAtUnix, r.Bytes, r.Reason = 100, 1, "pinned matrix"
		plan, err := EvaluateRetention([]RetentionRecord{r}, now)
		if err != nil {
			t.Fatalf("%s: %v", r.ID, err)
		}
		got := map[string][]string{
			"keep_no_expiry":     plan.KeepNoExpiry,
			"keep_active":        plan.KeepActive,
			"archive_or_compact": plan.ArchiveOrCompact,
			"candidate_forget":   plan.CandidateForget,
		}
		for bucket, ids := range got {
			in := len(ids) == 1 && ids[0] == r.ID
			if in != (bucket == tc.want) {
				t.Fatalf("%s: bucket %s = %v, want only in %s", r.ID, bucket, ids, tc.want)
			}
		}
	}
	pinnedForget := RetentionRecord{ID: "l3-pin", Tier: TierL3Forget, Pinned: true, CreatedAtUnix: 100, Reason: "x"}
	if _, err := EvaluateRetention([]RetentionRecord{pinnedForget}, now); err == nil {
		t.Fatal("a pinned record must never reach candidate_forget")
	}
}

// TestTierNamesCarryNoUnsourcedPromise guards review item 4: tier values must
// not read as an automatic purge or an unsourced "forever" guarantee.
func TestTierNamesCarryNoUnsourcedPromise(t *testing.T) {
	for _, tier := range []RetentionTier{TierL0NoExpiry, TierL1Active, TierL2Decay, TierL3Forget} {
		s := strings.ToLower(string(tier))
		for _, banned := range []string{"purge", "forever", "permanent", "eternal"} {
			if strings.Contains(s, banned) {
				t.Fatalf("tier %q contains %q", tier, banned)
			}
		}
	}
}
