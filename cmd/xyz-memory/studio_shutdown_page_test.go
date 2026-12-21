package main

import (
	"strings"
	"testing"
)

// The page must look at the reply before it says "stopped" (PR #52 review, must-fix 2).
func TestStudioStopButtonChecksReply(t *testing.T) {
	i := strings.Index(studioScript, "$('stopStudioBtn').onclick")
	if i < 0 {
		t.Fatal("no stop button handler in the page script")
	}
	fn := studioScript[i:]
	if j := strings.Index(fn, "\n};"); j > 0 {
		fn = fn[:j]
	}
	for _, want := range []string{"fetch('/api/shutdown'", "confirm(", "!r.ok", "studioStopped = true", "message_zh", "message_en", "stopNoReply"} {
		if !strings.Contains(fn, want) {
			t.Fatalf("stop handler lacks %q", want)
		}
	}
	if strings.Index(fn, "!r.ok") > strings.Index(fn, "studioStopped = true") {
		t.Fatal("page says stopped before it checked the reply")
	}
	for _, key := range []string{"stopBtn", "stopTitle", "stopped", "stopConfirm", "stopFail", "stopNoReply"} {
		if strings.Count(studioScript, "    "+key+": '") != 2 {
			t.Fatalf("I18N key %s must exist in both zh and en", key)
		}
	}
	if !strings.Contains(studioHTML, "id=\"stopStudioBtn\"") {
		t.Fatal("no stop button in the page")
	}
}
