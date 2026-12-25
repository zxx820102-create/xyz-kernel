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
	for _, want := range []string{"fetch('/api/shutdown'", "if (!await ask(", "!r.ok", "studioStopped = true", "message_zh", "message_en", "stopNoReply"} {
		if !strings.Contains(fn, want) {
			t.Fatalf("stop handler lacks %q", want)
		}
	}
	if strings.Index(fn, "!r.ok") > strings.Index(fn, "studioStopped = true") {
		t.Fatal("page says stopped before it checked the reply")
	}
	// A "did not stop" branch must return before the page says "stopped": a branch that
	// only says the failure and falls through shows 已关闭 and greys the page (review r2).
	// The failure lines are checked as lines, so a stray "!r.ok" elsewhere does not pass.
	for _, head := range []string{"if (!r.ok) {", "} catch (_) {"} {
		k := strings.Index(fn, head)
		if k < 0 {
			t.Fatalf("stop handler lacks the failure branch %q", head)
		}
		line := fn[k:]
		if e := strings.Index(line, "\n"); e > 0 {
			line = line[:e]
		}
		if !strings.HasSuffix(strings.TrimSpace(line), "return; }") && !strings.HasSuffix(strings.TrimSpace(line), "return;") {
			t.Fatalf("failure branch %q must end with return; got %q", head, line)
		}
		if strings.Contains(line, "&& false") || strings.Contains(line, "&& 0") {
			t.Fatalf("failure branch %q is switched off: %q", head, line)
		}
		if k > strings.Index(fn, "studioStopped = true") {
			t.Fatalf("failure branch %q comes after studioStopped = true", head)
		}
	}
	if !strings.Contains(fn, "disabled = false") {
		t.Fatal("a failed stop must make the button usable again")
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
