package contract

import (
	"math"
	"strings"
	"testing"
)

// TestEvaluateRetentionByteOverflow is the counterexample from review 1 item B:
// two valid records whose bytes sum past MaxInt64 used to wrap to a negative
// total with err == nil. The sums must stay exact or fail closed.
func TestEvaluateRetentionByteOverflow(t *testing.T) {
	cases := map[string][]RetentionRecord{
		"reclaimable": {
			{ID: "a", Tier: TierL3Forget, CreatedAtUnix: 1, Bytes: math.MaxInt64, Reason: "x"},
			{ID: "b", Tier: TierL3Forget, CreatedAtUnix: 1, Bytes: 1, Reason: "x"},
		},
		"retained": {
			{ID: "a", Tier: TierL0NoExpiry, CreatedAtUnix: 1, Bytes: math.MaxInt64, Reason: "x"},
			{ID: "b", Tier: TierL1Active, CreatedAtUnix: 1, Bytes: 1, Reason: "x"},
		},
	}
	for name, recs := range cases {
		plan, err := EvaluateRetention(recs, 2)
		if err == nil || !strings.Contains(err.Error(), "overflow") {
			t.Errorf("%s: want overflow error, got plan=%+v err=%v", name, plan, err)
		}
	}
	// Exactly MaxInt64 in each bucket is still representable and must pass.
	ok := []RetentionRecord{
		{ID: "a", Tier: TierL3Forget, CreatedAtUnix: 1, Bytes: math.MaxInt64 - 1, Reason: "x"},
		{ID: "b", Tier: TierL3Forget, CreatedAtUnix: 1, Bytes: 1, Reason: "x"},
		{ID: "c", Tier: TierL0NoExpiry, CreatedAtUnix: 1, Bytes: math.MaxInt64, Reason: "x"},
	}
	plan, err := EvaluateRetention(ok, 2)
	if err != nil || plan.ReclaimableBytes != math.MaxInt64 || plan.RetainedBytes != math.MaxInt64 {
		t.Fatalf("boundary sums: plan=%+v err=%v", plan, err)
	}
}
