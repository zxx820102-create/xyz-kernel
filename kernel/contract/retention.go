package contract

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// RetentionAdvisoryNotice is attached to every RetentionPlan to make explicit
// that EvaluateRetention is a pure, non-executing planner. Deletion authority
// belongs exclusively to the human owner (Zack), and local vault forgetting
// carries documented exceptions (backups, exports, AI chat copies, APFS
// snapshots, and old SSD blocks).
const RetentionAdvisoryNotice = "advisory only: does not delete or modify any files; deletion requires owner approval and is subject to vault forget exceptions"

// RetentionTier classifies records in the advisory memory planner, from
// records with no expiry date set (L0_no_expiry) to forgetting candidates
// (L3_forget). Tiers are labels for planning only; none of them deletes or
// guarantees retention of anything.
type RetentionTier string

const (
	TierL0NoExpiry RetentionTier = "L0_no_expiry"
	TierL1Active   RetentionTier = "L1_active"
	TierL2Decay    RetentionTier = "L2_decay"
	TierL3Forget   RetentionTier = "L3_forget"
)

// RetentionRecord declares the explicit lifecycle contract of one memory item,
// preventing temporary handoffs or superseded notes from masquerading as timeless truth.
type RetentionRecord struct {
	ID            string        `json:"id"`
	Tier          RetentionTier `json:"tier"`
	CreatedAtUnix int64         `json:"created_at_unix"`
	ExpiresAtUnix int64         `json:"expires_at_unix,omitempty"`
	SupersededBy  string        `json:"superseded_by,omitempty"`
	// Pinned has exactly one effect: Validate rejects a record that is both
	// Pinned and L3_forget, so a pinned record can never be listed in
	// CandidateForget. Pinned does not move a record between buckets: a pinned
	// L0/L1/L2 record that is expired or superseded is still listed in
	// ArchiveOrCompact (still advisory), and an unpinned L0_no_expiry record
	// still enters KeepNoExpiry. L0_no_expiry only means "no expiry date is
	// set"; it is not a promise that the record will be kept.
	Pinned bool   `json:"pinned,omitempty"`
	Bytes  int64  `json:"bytes"`
	Reason string `json:"reason"`
}

// Validate enforces fail-closed invariants for a single retention record.
func (r RetentionRecord) Validate() error {
	id := strings.TrimSpace(r.ID)
	if id == "" {
		return errors.New("retention: empty id")
	}
	if strings.TrimSpace(r.Reason) == "" {
		return errors.New("retention: empty reason")
	}
	if r.CreatedAtUnix <= 0 {
		return errors.New("retention: created_at_unix must be positive")
	}
	if r.Bytes < 0 {
		return errors.New("retention: bytes must be non-negative")
	}
	if r.ExpiresAtUnix != 0 && r.ExpiresAtUnix <= r.CreatedAtUnix {
		return errors.New("retention: expires_at_unix must be greater than created_at_unix")
	}
	sup := strings.TrimSpace(r.SupersededBy)
	if sup != "" && sup == id {
		return errors.New("retention: record cannot supersede itself")
	}
	switch r.Tier {
	case TierL0NoExpiry:
		if r.ExpiresAtUnix != 0 {
			return errors.New("retention: L0_no_expiry cannot set expires_at_unix")
		}
		return nil
	case TierL1Active:
		return nil
	case TierL2Decay:
		if r.ExpiresAtUnix == 0 && sup == "" {
			return errors.New("retention: L2_decay requires expires_at_unix or superseded_by")
		}
		return nil
	case TierL3Forget:
		if r.Pinned {
			return errors.New("retention: L3_forget cannot be pinned")
		}
		return nil
	default:
		return fmt.Errorf("retention: invalid tier %q", r.Tier)
	}
}

// RetentionPlan summarizes a deterministic, advisory-only retention evaluation at nowUnix.
// It never executes deletions or mutates storage.
type RetentionPlan struct {
	AdvisoryOnly     bool     `json:"advisory_only"`
	Notice           string   `json:"notice"`
	KeepNoExpiry     []string `json:"keep_no_expiry"`
	KeepActive       []string `json:"keep_active"`
	ArchiveOrCompact []string `json:"archive_or_compact"`
	CandidateForget  []string `json:"candidate_forget"`
	RetainedBytes    int64    `json:"retained_bytes"`
	ReclaimableBytes int64    `json:"reclaimable_bytes"`
}

// EvaluateRetention validates all records and partitions them into advisory
// preserve vs. compact/forget candidate sets with exact byte accounting: if a
// bucket total would exceed MaxInt64 it returns an error instead of wrapping.
// It never deletes files or mutates any store.
func EvaluateRetention(records []RetentionRecord, nowUnix int64) (RetentionPlan, error) {
	plan := RetentionPlan{
		AdvisoryOnly: true,
		Notice:       RetentionAdvisoryNotice,
	}
	seen := make(map[string]struct{}, len(records))
	for _, r := range records {
		if err := r.Validate(); err != nil {
			return RetentionPlan{}, err
		}
		id := strings.TrimSpace(r.ID)
		if _, dup := seen[id]; dup {
			return RetentionPlan{}, fmt.Errorf("retention: duplicate id %q", id)
		}
		seen[id] = struct{}{}

		expired := r.ExpiresAtUnix != 0 && nowUnix >= r.ExpiresAtUnix
		superseded := strings.TrimSpace(r.SupersededBy) != ""

		var err error
		switch {
		case r.Tier == TierL3Forget:
			plan.CandidateForget = append(plan.CandidateForget, id)
			err = addBytes(&plan.ReclaimableBytes, r.Bytes)
		case r.Tier == TierL0NoExpiry && !superseded:
			plan.KeepNoExpiry = append(plan.KeepNoExpiry, id)
			err = addBytes(&plan.RetainedBytes, r.Bytes)
		case expired || superseded:
			plan.ArchiveOrCompact = append(plan.ArchiveOrCompact, id)
			err = addBytes(&plan.ReclaimableBytes, r.Bytes)
		default:
			plan.KeepActive = append(plan.KeepActive, id)
			err = addBytes(&plan.RetainedBytes, r.Bytes)
		}
		if err != nil {
			return RetentionPlan{}, fmt.Errorf("retention: record %q: %w", id, err)
		}
	}
	return plan, nil
}

// addBytes adds n to *sum, failing closed on int64 overflow. Validate already
// guarantees n >= 0, and sums start at 0, so only the upper bound can break.
func addBytes(sum *int64, n int64) error {
	if n > math.MaxInt64-*sum {
		return errors.New("byte total overflows int64")
	}
	*sum += n
	return nil
}
