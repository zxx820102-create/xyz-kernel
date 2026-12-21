package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/atom"
)

func TestReportAtomMergePendingCorrectionNotice(t *testing.T) {
	var stdout, stderr bytes.Buffer
	rep := atom.MergeReport{
		SkippedUnauthorized: 1,
		PendingCorrections: []atom.PendingCorrection{
			{RemoteID: "meet-10am", Supersedes: "meet-9am", Author: "alice"},
		},
	}
	reportAtomMerge(&stdout, &stderr, rep)
	if !strings.Contains(stdout.String(), `"pending_corrections"`) || !strings.Contains(stdout.String(), `"meet-10am"`) {
		t.Fatalf("stdout missing pending_corrections JSON: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "1 remote correction(s)") {
		t.Fatalf("stderr missing pending correction notice: %s", stderr.String())
	}
	// Only the original author can supersede a record, so the notice must state facts and must not
	// promise an "accept" step the local owner cannot take.
	low := strings.ToLower(stderr.String())
	for _, bad := range []string{"accept", "keep local", "inspect"} {
		if strings.Contains(low, bad) {
			t.Fatalf("notice promises an action that is not available (%q): %s", bad, stderr.String())
		}
	}
	if !strings.Contains(stderr.String(), "pending_corrections") {
		t.Fatalf("notice should say where to look: %s", stderr.String())
	}
}
