package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// dailyVault seals each note into a volume named for the day it was saved.
func dailyVault(t *testing.T, notes map[string]int) (dir string, key [32]byte, ids map[string]string) {
	t.Helper()
	dir, key, ids = filepath.Join(t.TempDir(), "vault"), [32]byte{11}, map[string]string{}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for text, days := range notes {
		role := "note"
		if strings.HasPrefix(text, "聊天：") {
			role = "user"
		}
		r := makeRecord("text", zeroSHA, text, role, text)
		raw, err := encodeRows([]record{r})
		if err != nil || seal(formatConflictFreeVolumeName(dir, raw, time.Now().AddDate(0, 0, -days)), key, raw) != nil {
			t.Fatal(err)
		}
		ids[text] = r["id"]
	}
	return dir, key, ids
}

func askedToday(t *testing.T, h http.Handler) (view struct {
	Off            bool
	Still, Changed int
	Item           *vaultSearchItem
}) {
	t.Helper()
	rec := iconRequest(h, http.MethodGet, "/api/daily", "", nil)
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &view) != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	return view
}

func TestOneOldNoteADay(t *testing.T) {
	const plan, fact, fresh = "打算明年三月搬到青岛", "外婆的生日是九月初八", "今天刚写的打算"
	dir, key, ids := dailyVault(t, map[string]int{
		plan: 20, fact: 200, fresh: 0, "聊天：我打算学吉他": 90, "计划" + strings.Repeat("很长的一页日记。", 60): 100,
	})
	h := newStudioHandler(dir, key, iconTok)
	answer := func(body string) int { return iconRequest(h, http.MethodPost, "/api/daily", body, nil).Code }

	// A plan before a fact that is ten times as old; never a chat, a page of a diary or what was written today.
	if v := askedToday(t, h); v.Item == nil || v.Item.Text != plan {
		t.Fatalf("%+v", v.Item)
	}
	if v := askedToday(t, h); v.Item == nil || v.Item.Text != plan {
		t.Error("another question after a reload")
	}
	for _, bad := range []string{`{"id":"` + ids[plan] + `","answer":"maybe"}`, `{"id":"nope","answer":"still"}`, `{}`} {
		if c := answer(bad); c != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, c)
		}
	}
	if c := answer(`{"id":"` + ids[plan] + `","answer":"still"}`); c != 200 {
		t.Fatal(c)
	}
	if v := askedToday(t, h); v.Item != nil || v.Still != 1 {
		t.Errorf("one a day: %+v", v)
	}

	// What was confirmed says so, to the person and to an AI.
	today := time.Now().In(searchLoc).Format(time.DateOnly)
	res, err := searchVaultContext(dir, key, searchOpts{Query: "青岛"})
	if err != nil || len(res.Matches) != 1 || res.Matches[0].Confirmed != today {
		t.Fatalf("%+v %v", res.Matches, err)
	}
	if out, _ := mcpSearchCall(newMCPSession(), dir, key, "青岛", 10); !strings.Contains(out, "| STILL HELD on "+today+"]") {
		t.Error(out)
	}

	// The file is sealed: neither the note nor its ID can be read in it.
	raw, err := os.ReadFile(filepath.Join(dir, askedFile))
	if err != nil || bytes.Contains(raw, []byte(ids[plan][:shortIDLen])) || bytes.Contains(raw, []byte("青岛")) {
		t.Error("the answers lie open", err)
	}

	// The next days: the fact, then nothing until the plan is due again, each time after twice as long.
	state, day := loadAsked(dir, key), time.Now()
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	on := func(d int) string { return snap.byID[state.pick(snap, day.AddDate(0, 0, d))]["text"] }
	if on(1) != fact {
		t.Errorf("tomorrow: %q", on(1))
	}
	state.answer(ids[fact], "later", day.AddDate(0, 0, 1))
	if got := on(2); got == fact {
		t.Error("put off, and asked again the next day")
	}
	state.answer(ids[fresh], "still", day.AddDate(0, 0, 4))
	if on(9) != fact || on(29) != fact {
		t.Errorf("put off for a week: %q, %q", on(9), on(29))
	}
	if on(31) != plan {
		t.Errorf("after a month: %q", on(31))
	}
	state.answer(ids[plan], "still", day.AddDate(0, 0, 31))
	state.answer(ids[fact], "still", day.AddDate(0, 0, 32))
	if got := on(62); got != fact && got != fresh {
		t.Errorf("confirmed twice, asked again after a month: %q", got)
	}
	if state.confirmed(ids[fact]) == "" || state.confirmed(ids[plan]) == "" {
		t.Error("the day of the answer is lost")
	}
}

func TestDailyQuestionEndsWhereItShould(t *testing.T) {
	const plan = "打算明年三月搬到青岛"
	dir, key, ids := dailyVault(t, map[string]int{plan: 20, "外婆的生日是九月初八": 30})
	h := newStudioHandler(dir, key, iconTok)

	// Turned off means no question; turned on, it is there again.
	iconRequest(h, http.MethodPost, "/api/daily", `{"off":true}`, nil)
	if v := askedToday(t, h); v.Item != nil || !v.Off {
		t.Errorf("off: %+v", v)
	}
	iconRequest(h, http.MethodPost, "/api/daily", `{"off":false}`, nil)

	// Changed: the new sentence replaces the note, and neither the old one nor its confirmation counts any more.
	if _, err := keepSentence(dir, key, "", "不搬了，留在成都", []string{ids[plan]}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c := iconRequest(h, http.MethodPost, "/api/daily", `{"id":"`+ids[plan]+`","answer":"changed"}`, nil).Code; c != 200 {
		t.Fatal(c)
	}
	if v := askedToday(t, h); v.Changed != 1 || v.Item != nil {
		t.Errorf("%+v", v)
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	if got := loadAsked(dir, key).pick(snap, time.Now().AddDate(0, 0, 40)); got == ids[plan] {
		t.Error("asks about a note that was replaced")
	}

	// Forgotten: with the next answer nothing about it is left in the file.
	if n, err := forgetRecord(dir, key, ids[plan]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	iconRequest(h, http.MethodPost, "/api/daily", `{"off":false}`, nil)
	if s := loadAsked(dir, key); s.note(ids[plan]).At != "" || s.Changed != 1 {
		t.Errorf("%+v", s)
	}

	// A damaged file costs a repeated question, nothing else.
	if err := os.WriteFile(filepath.Join(dir, askedFile), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := askedToday(t, h); v.Item == nil {
		t.Error("no question any more")
	}
	if c := iconRequest(h, http.MethodPost, "/api/daily", `{"id":"`+ids["外婆的生日是九月初八"]+`","answer":"still"}`, nil).Code; c != 200 {
		t.Error("cannot be answered any more", c)
	}
}

// Putting a question off says nothing about the note, and neither does an
// answer about one that was replaced meanwhile.
func TestOnlyAConfirmationConfirms(t *testing.T) {
	const plan = "打算明年三月搬到青岛"
	dir, key, ids := dailyVault(t, map[string]int{plan: 200})
	id, now := ids[plan], time.Now()
	var s askedState
	s.answer(id, "still", now.AddDate(0, 0, -40))
	first := s.confirmed(id)
	s.answer(id, "later", now)
	if s.confirmed(id) != first || first == now.In(searchLoc).Format(time.DateOnly) {
		t.Errorf("put off, but shown as confirmed on %s", s.confirmed(id))
	}
	if n := s.note(id); n.due(now.AddDate(0, 0, 6)) || !n.due(now.AddDate(0, 0, 8)) {
		t.Error("put off for a week, also when it had been confirmed before")
	}
	s.answer(id, "still", now)
	s.answer(id, "still", now)
	if s.Still != 2 || s.note(id).Still != 2 {
		t.Errorf("a double click counted twice: %+v", s)
	}

	h := newStudioHandler(dir, key, iconTok)
	change, err := keepSentence(dir, key, "", "不搬了，留在成都", []string{id}, now)
	if err != nil {
		t.Fatal(err)
	}
	if rec := iconRequest(h, http.MethodPost, "/api/daily", `{"id":"`+id+`","answer":"still"}`, nil); rec.Code != http.StatusConflict {
		t.Errorf("an old page confirmed what was replaced: %d", rec.Code)
	}
	if n, err := forgetRecord(dir, key, change); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if res, err := searchVaultContext(dir, key, searchOpts{Query: "青岛"}); err != nil || res.Matches[0].Confirmed != "" {
		t.Errorf("%+v %v", res.Matches, err)
	}

	// Forgotten on the page: nothing about it stays in the file.
	iconRequest(h, http.MethodPost, "/api/daily", `{"id":"`+id+`","answer":"still"}`, nil)
	if loadAsked(dir, key).note(id).At == "" {
		t.Fatal("the answer was not kept")
	}
	if rec := iconRequest(h, http.MethodPost, "/api/forget", `{"id":"`+id+`","confirm":true}`, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	if n := loadAsked(dir, key).note(id); n.At != "" {
		t.Errorf("%+v", n)
	}
}

func TestDailyQuestionOnThePage(t *testing.T) {
	for _, s := range []string{
		"if (daily.item) return dailyStep(daily.item);",
		"if (await decide({ action: 'save', text, replaces: [m.id] }, key, U().kept, say)) { shut(); await askDaily({ id: m.id, answer: 'changed' }); }",
		"if (!drafts.has('daily ' + (daily.item || {}).id)) askDaily(); }); // the page may have been open since yesterday",
		"$('dailyBtn').onclick = () => askDaily({ off: !daily.off });",
		"await doSearch(); await askDaily();",                                    // forgotten: do not go on asking about it
		"if (!draft.startsWith('daily ')) await askDaily();",                     // changed elsewhere on the page
		"((unsaved() && !boxIsKept) || halfDone())) e.preventDefault(); };",      // words in the small form count as well
		"if (nudgeOff === todayIs() || !total",                                   // a page left open asks again tomorrow
		"before.filter(p => !waiting.some(w => w.id === p.id)).forEach(rescue);", // decided on another page
		"if (!asked()) $('note').value = T().sampleText;",
		"$('note').value = asked() ? $('note').value.trimEnd() + '\\n' + d.text : d.text;", // rescued words never push out others
	} {
		if !strings.Contains(studioScript, s) {
			t.Errorf("missing %q", s)
		}
	}
}
