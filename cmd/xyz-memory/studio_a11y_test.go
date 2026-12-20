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
		"$('file').onchange = async e => { const f = e.target.files[0]; e.target.value = '';",
		"cb.setAttribute('aria-label', T().pick(brief(m.text)));",
		"$('msg').textContent = T().emptyNote;",
	} {
		if !strings.Contains(studioHTML, want) {
			t.Fatalf("missing %q", want)
		}
	}
	for _, id := range []string{"note", "src", "q"} {
		if !regexp.MustCompile(`id="` + id + `"[^>]* aria-label="[^"]+"`).MatchString(studioHTML) {
			t.Fatalf("#%s has no accessible name in markup", id)
		}
		if !strings.Contains(studioHTML, "$('"+id+"').setAttribute('aria-label', t.") {
			t.Fatalf("#%s name does not follow the language switch", id)
		}
	}
	for _, k := range []string{"noteLabel:", "srcLabel:", "searchLabel:", "pick:", "emptyNote:"} {
		if strings.Count(studioHTML, k) != 2 {
			t.Fatalf("i18n key %s must exist in both zh and en", k)
		}
	}
}
