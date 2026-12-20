package main

import (
	"strings"
	"testing"
)

// After a forget, Studio searches the sentence again for real and says so.
func TestStudioUIShowsForgetResult(t *testing.T) {
	fn := strings.Index(studioHTML, "async function forgetMemory(id, button, noReceipt, text) {")
	if fn < 0 {
		t.Fatal("missing forgetMemory")
	}
	body := studioHTML[fn:]
	body = body[:strings.Index(body, "\n}\n")]
	order := []string{
		"fetch('/api/forget'",
		"$('msg').textContent = T().forgot(j.forgotten);",
		"await doSearch();",
		// forgotten:0 (e.g. another tab already deleted it): keep "not found", never say deleted.
		"if (!(j.forgotten > 0)) return;",
		"const version = forgetVersion;",
		"const c = await fetch('/api/search?q=' + encodeURIComponent(text.slice(0, 200)));",
		"if (!c.ok || version !== forgetVersion) return;",
		"const hits = (d.matches || []).filter(m => m.id === id || m.text === text).length;",
		"$('msg').textContent = T().forgotten(d.total, hits);",
	}
	at := 0
	for _, s := range order {
		i := strings.Index(body[at:], s)
		if i < 0 {
			t.Fatalf("missing or out of order: %q", s)
		}
		at += i + len(s)
	}
	for _, s := range []string{
		"forget.onclick = () => forgetMemory(m.id, forget, omit.checked, m.text);",
		"forgotten: (n, hits) => '这句已删除。库里还剩 ' + n + ' 条；再搜这句：' + hits + ' 条' + (hits ? '（别的来源里还存着一模一样的一句）' : '') + '。'",
		"forgotten: (n, hits) => 'Deleted. ' + n + ' left in the vault; searching this sentence again finds ' + hits + (hits ? ' (an identical sentence is still stored from another source)' : '') + '.'",
	} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("missing %q", s)
		}
	}
}
