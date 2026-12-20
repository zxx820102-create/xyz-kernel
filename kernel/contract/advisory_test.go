package contract

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRetentionPlanIsAdvisoryOnly is a counterexample guard for review item 4:
// the serialized plan must say it is advisory only, carry the notice, and must
// not use bucket names that read as automatic deletion or an unsourced
// "forever" promise. It only uses APIs that existed before the rename, so it
// can be run against the original commit to show it was red there.
func TestRetentionPlanIsAdvisoryOnly(t *testing.T) {
	plan, err := EvaluateRetention(nil, 1)
	if err != nil {
		t.Fatalf("EvaluateRetention(nil): %v", err)
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, `"advisory_only":true`) || !strings.Contains(s, `"notice":"advisory only`) {
		t.Fatalf("plan JSON must declare advisory_only and notice: %s", s)
	}
	lower := strings.ToLower(s)
	for _, banned := range []string{"purge", "forever", "permanent", "eternal"} {
		if strings.Contains(lower, banned) {
			t.Fatalf("plan JSON must not contain %q: %s", banned, s)
		}
	}
}
