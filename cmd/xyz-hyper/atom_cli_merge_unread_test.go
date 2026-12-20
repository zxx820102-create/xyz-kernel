package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// REVIEW-ATOM1-2 (claude-drain rev2): of 4 remote lines, a corrupt one and one over 64KB were dropped by
// ReadAll without a trace; the report said all zeros and merge exited 0. Unread remote lines must be counted
// in the report and named on stderr.
func TestAtomCLIMergeReportsUnreadableRemoteLines(t *testing.T) {
	dir := t.TempDir()
	local, remote := filepath.Join(dir, "local.jsonl"), filepath.Join(dir, "remote.jsonl")
	body := strings.Join([]string{
		`{"id":"good1","from":"a","to":"b",` + atomPubTail,
		`{"id":"bad", this is not json`,
		`{"id":"huge","from":"a","to":"` + strings.Repeat("x", 70*1024) + `",` + atomPubTail,
		`{"id":"good2","from":"c","to":"d",` + atomPubTail,
		`{"id":"cut","from":"e"`,
	}, "\n")
	if err := os.WriteFile(remote, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := runAtomMerge(local, remote, "")
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	reportAtomMerge(&stdout, &stderr, rep)
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("report is not JSON: %v %q", err, stdout.String())
	}
	want := `"remote_unread":{"skipped_oversize":1,"skipped_truncated":1,"skipped_corrupt":1}`
	if rep.Added != 2 || !strings.Contains(stdout.String(), want) {
		t.Errorf("report %q, want added 2 and %s", stdout.String(), want)
	}
	if msg := stderr.String(); !strings.Contains(msg, "3 remote lines could not be read and were not merged") ||
		!strings.Contains(msg, "1 corrupt") || !strings.Contains(msg, "1 over 65536 bytes") || !strings.Contains(msg, "1 cut off") {
		t.Errorf("stderr did not say what was skipped: %q", msg)
	}
	stdout.Reset()
	stderr.Reset()
	rep, err = runAtomMerge(local, local, "")
	if err != nil {
		t.Fatal(err)
	}
	if reportAtomMerge(&stdout, &stderr, rep); stderr.Len() != 0 {
		t.Errorf("clean merge printed a skip notice: %q", stderr.String())
	}
}
