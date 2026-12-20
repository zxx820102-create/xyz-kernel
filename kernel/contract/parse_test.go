package contract

import (
	"strings"
	"testing"
)

// TestParseRetentionRecordsStrict pins the strict decoder the CLI now uses
// (review 1 item A): unknown fields, trailing data, null, and payloads over
// MaxBytes are all rejected.
func TestParseRetentionRecordsStrict(t *testing.T) {
	rec := `{"id":"r","tier":"L3_forget","created_at_unix":1,"bytes":1,"reason":"x"}`
	bad := map[string]string{
		"unknown field": `[{"id":"r","tier":"L3_forget","created_at_unix":1,"bytes":1,"reason":"x","pined":true}]`,
		"trailing data": "[" + rec + "] []",
		"null":          "null",
		"not array":     rec,
		"oversize":      "[" + rec + "]" + strings.Repeat(" ", MaxBytes),
	}
	for name, payload := range bad {
		if recs, err := ParseRetentionRecords([]byte(payload)); err == nil {
			t.Errorf("%s: want error, got %+v", name, recs)
		}
	}
	recs, err := ParseRetentionRecords([]byte("[" + rec + "]"))
	if err != nil || len(recs) != 1 || recs[0].ID != "r" || recs[0].Tier != TierL3Forget {
		t.Fatalf("valid array: recs=%+v err=%v", recs, err)
	}
	if recs, err := ParseRetentionRecords([]byte("[]")); err != nil || len(recs) != 0 {
		t.Fatalf("empty array: recs=%+v err=%v", recs, err)
	}
}
