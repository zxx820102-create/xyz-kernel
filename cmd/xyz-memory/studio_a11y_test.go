package main

import (
	"regexp"
	"strings"
	"testing"
)

// PIT-Z1220-04: the import area must work with a keyboard and a screen reader.
func TestStudioImportAccessible(t *testing.T) {
	if strings.Contains(studioHTML, `<div class="drop"`) {
		t.Fatal("drop zone is a plain div: keyboard users cannot reach the file picker")
	}
	for _, want := range []string{
		`<button type="button" class="drop" id="drop">`,
		`<div class="msg" id="msg" role="status" aria-live="polite">`,
		"$('drop').onclick = () => $('file').click();",
		"$('file').onchange = e => { const picked = Array.from(e.target.files); e.target.value = ''; importFiles(picked); };",
		"cb.setAttribute('aria-label', T().pick(brief(m.text)));",
		"$('msg').textContent = T().emptyNote;",
	} {
		if !strings.Contains(studioHTML, want) {
			t.Fatalf("missing %q", want)
		}
	}
	for _, id := range []string{"note"} { // one box, for writing and for finding
		if !regexp.MustCompile(`id="` + id + `"[^>]* aria-label="[^"]+"`).MatchString(studioHTML) {
			t.Fatalf("#%s has no accessible name in markup", id)
		}
		if !strings.Contains(studioHTML, "$('"+id+"').setAttribute('aria-label', t.") {
			t.Fatalf("#%s name does not follow the language switch", id)
		}
	}
	for _, k := range []string{"noteLabel:", "actsOf:", "pick:", "emptyNote:"} {
		if strings.Count(studioHTML, k) != 2 {
			t.Fatalf("i18n key %s must exist in both zh and en", k)
		}
	}
}

// PIT-Z1220-02: each Forget button says which record it removes, success is
// announced, and the selection-reset button no longer looks like a delete.
func TestStudioForgetNamesRecord(t *testing.T) {
	for _, want := range []string{
		"forget.setAttribute('aria-label', T().forgetOne(brief(m.text)));",
		"$('msg').textContent = T().forgot(j.forgotten);",
		`<button class="soft" id="clearBtn">取消勾选</button>`,
		"clear: '取消勾选'",
		"clear: 'Clear selection'",
	} {
		if !strings.Contains(studioHTML, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(studioHTML, ">清空<") || strings.Contains(studioHTML, "clear: '清空'") {
		t.Fatal("清空 still names the selection reset")
	}
	for _, k := range []string{"forgetOne:", "forgot:", "forgetAsk:"} {
		if strings.Count(studioHTML, k) != 2 {
			t.Fatalf("i18n key %s must exist in both zh and en", k)
		}
	}
}
