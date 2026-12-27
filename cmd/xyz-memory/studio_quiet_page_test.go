package main

import (
	"regexp"
	"strings"
	"testing"
)

// The page grew one block at a time until, with 14 entries, it showed 2164
// characters and 90 things to press, and the box for finding something began
// 767 pixels down. This keeps it from growing back: whoever adds something to
// the first page has to take something away, or put it in the settings.
func TestFirstPageStaysQuiet(t *testing.T) {
	room := studioMarkup[strings.Index(studioMarkup, `<div id="room">`):strings.Index(studioMarkup, `<div id="settings" hidden>`)]
	if n := strings.Count(room, "<button"); n > 9 {
		t.Errorf("%d buttons on the first page", n)
	}
	if n := len(regexp.MustCompile(`<textarea|<input type="text"`).FindAllString(room, -1)); n != 1 {
		t.Errorf("%d boxes to write in; there is one, for writing and for finding", n)
	}
	box := strings.Index(room, `id="note"`)
	for _, id := range []string{"nudge", "firstRun", "searchOpts", "list"} {
		if at := strings.Index(room, `id="`+id+`"`); at < box {
			t.Errorf("#%s comes before the box", id)
		}
	}
	// Shown only when there is a reason, one at a time, and never while someone is typing.
	for _, id := range []string{"hero", "waitingCard", "nudge", "firstRun", "searchOpts"} {
		if !regexp.MustCompile(`id="` + id + `"[^>]* hidden>`).MatchString(room) {
			t.Errorf("#%s is there before it has anything to say", id)
		}
	}
	if !strings.Contains(studioScript, "waiting.length || asked()) return null;") {
		t.Error("the reminder talks into what the person is doing")
	}
	if !strings.Contains(studioScript, "waiting.slice(0, 1).map(p =>") {
		t.Error("the AI's sentences must be asked about one at a time")
	}
	// An entry shows its words; what can be done with it opens on request.
	entry := studioScript[strings.Index(studioScript, "function entry(m, q, at) {"):strings.Index(studioScript, "function fillActs(")]
	if !strings.Contains(entry, "at < 3 ? q : ''") {
		t.Error("the offer to change one's mind stands beside every entry again")
	}
	if !strings.Contains(entry, "row.hidden = true;") || strings.Contains(entry, "forgetBtn") {
		t.Error("every entry shows its buttons again")
	}
}

// The question before something that cannot be undone starts on the button that does nothing.
func TestQuestionsStartOnTheSafeButton(t *testing.T) {
	for _, s := range []string{"$(careful ? 'askNo' : 'askYes').focus();", "box.onclose = () => resolve(answer);", "T().forgetBtn, true)) return;"} {
		if !strings.Contains(studioScript, s) {
			t.Errorf("missing %q", s)
		}
	}
	if strings.Contains(studioScript, "confirm(") {
		t.Error("the browser's own box cannot say what its buttons do")
	}
}
