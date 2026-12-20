package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContractRetentionCLIIsStrict is the counterexample from review 1 item A:
// "contract retention" used json.Unmarshal, so a misspelled "pinned" was
// silently dropped and an L3 record still became a forget candidate (exit 0),
// while "contract check retention" rejected the same record. The CLI path
// must reject unknown fields, trailing data, and payloads over 1 MiB.
func TestContractRetentionCLIIsStrict(t *testing.T) {
	dir := t.TempDir()
	rec := `{"id":"r","tier":"L3_forget","created_at_unix":1,"bytes":1,"reason":"x"}`
	cases := map[string]string{
		"unknown field": `[{"id":"r","tier":"L3_forget","created_at_unix":1,"bytes":1,"reason":"x","pined":true}]`,
		"trailing data": "[" + rec + "] []",
		"oversize":      "[" + rec + "]" + strings.Repeat(" ", 1<<20),
	}
	for name, payload := range cases {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".json")
		if err := os.WriteFile(p, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if plan, err := runContractRetention(p, 2); err == nil {
			t.Errorf("%s: want error, got plan %+v", name, plan)
		}
	}
	if _, err := runContractRetention(filepath.Join(dir, "missing.json"), 2); err == nil {
		t.Fatal("missing file: want error")
	}
}
