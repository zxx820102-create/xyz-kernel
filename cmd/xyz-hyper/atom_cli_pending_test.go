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
}
