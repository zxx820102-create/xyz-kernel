package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func propose(t *testing.T, sess *mcpSession, dir string, key [32]byte, sentence string, replaces ...string) (text string, refused bool) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"name": mcpProposeTool, "arguments": map[string]any{"sentence": sentence, "replaces": replaces}})
	if err != nil {
		t.Fatal(err)
	}
	resp := handleMCPToolCall(sess, dir, key, "", 1, raw)
	if resp.Error != nil {
		t.Fatalf("%v", resp.Error)
	}
	return resp.Result.(map[string]any)["content"].([]map[string]string)[0]["text"], mcpRefused(resp)
}

func proposalRoom(t *testing.T) (dir string, key [32]byte, old string) {
	t.Helper()
	dir, key = filepath.Join(t.TempDir(), "vault"), [32]byte{6}
	row := makeRecord("chatgpt", zeroSHA, "a", "user", "国庆想去云南玩一周")
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{row}, 100); err != nil {
		t.Fatal(err)
	}
	return dir, key, row["id"]
}

// What an AI hands over is not a memory: no search, count or export sees it, on
// disk it is sealed, and only the person's Save turns it into one.
func TestProposalIsNotAMemoryUntilThePersonSaves(t *testing.T) {
	dir, key, old := proposalRoom(t)
	const sentence = "国庆原来打算去云南，现在改去青岛"
	text, refused := propose(t, newMCPSession(), dir, key, sentence, old[:12])
	if refused || !strings.Contains(text, "Not saved yet") || !strings.Contains(text, sentence) || !strings.Contains(text, "(1 waiting)") {
		t.Fatalf("the AI must be told it is not saved: %s", text)
	}
	if out := mcpSearchText(t, dir, key, "青岛", 10); strings.Contains(out, sentence) {
		t.Fatalf("a proposal was found by a search:\n%s", out)
	}
	if st, err := vaultStatsDir(dir, key); err != nil || st.Total != 1 {
		t.Fatalf("a proposal was counted: %+v %v", st, err)
	}
	ids, err := proposalIDs(dir)
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	if b, err := os.ReadFile(proposalPath(dir, ids[0])); err != nil || strings.Contains(string(b), "青岛") || !privateFile(proposalPath(dir, ids[0]), maxCapsule) {
		t.Fatalf("not sealed and private: %v", err)
	}

	h := newStudioHandler(dir, key, iconTok)
	var got struct{ Items []proposalView }
	rec := iconRequest(h, http.MethodGet, "/api/proposals", "", nil)
	if json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Items) != 1 || got.Items[0].Text != sentence || len(got.Items[0].Replaces) != 1 || got.Items[0].Replaces[0].ID != old {
		t.Fatalf("Studio must show the sentence and what it replaces: %s", rec.Body)
	}
	// The person changes the words, then saves with the old entry still ticked.
	save := `{"action":"save","id":"` + ids[0] + `","text":"国庆改去青岛，房子订好了","replaces":["` + old + `"]}`
	if rec := iconRequest(h, http.MethodPost, "/api/proposals", save, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	out := mcpSearchText(t, dir, key, "云南", 10)
	if !strings.Contains(out, "CURRENT, replaces "+old[:12]+"] 国庆改去青岛，房子订好了") || strings.Contains(out, sentence) {
		t.Fatalf("the person's own words must be what is kept:\n%s", out)
	}
	if ids, _ := proposalIDs(dir); len(ids) != 0 {
		t.Fatal("still waiting after Save")
	}
	if rec := iconRequest(h, http.MethodPost, "/api/proposals", save, nil); rec.Code != http.StatusConflict {
		t.Fatalf("saved twice: %d", rec.Code)
	}
}

func TestProposalDropLeavesNothing(t *testing.T) {
	dir, key, _ := proposalRoom(t)
	propose(t, newMCPSession(), dir, key, "妈妈对青霉素过敏")
	ids, _ := proposalIDs(dir)
	h := newStudioHandler(dir, key, iconTok)
	if rec := iconRequest(h, http.MethodPost, "/api/proposals", `{"action":"drop","id":"`+ids[0]+`"}`, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	left, err := os.ReadDir(filepath.Join(dir, proposalDir))
	if err != nil || len(left) != 0 {
		t.Fatalf("left behind: %v %v", left, err)
	}
	if out := mcpSearchText(t, dir, key, "青霉素", 10); strings.Contains(out, "妈妈") {
		t.Fatal("a refused sentence was kept")
	}
}

// Deciding needs the token, this page's origin and a well-formed request.
func TestProposalDecisionIsGuarded(t *testing.T) {
	dir, key, _ := proposalRoom(t)
	propose(t, newMCPSession(), dir, key, "妈妈对青霉素过敏")
	ids, _ := proposalIDs(dir)
	h := newStudioHandler(dir, key, iconTok)
	save := `{"action":"save","id":"` + ids[0] + `","text":"妈妈对青霉素过敏"}`
	for name, c := range map[string]struct {
		method, body string
		code         int
		edit         func(*http.Request)
	}{
		"no token":     {http.MethodPost, save, 401, func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }},
		"list, no tok": {http.MethodGet, "", 401, func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }},
		"other page":   {http.MethodPost, save, 403, func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:9999") }},
		"plain form":   {http.MethodPost, save, 400, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }},
		"no action":    {http.MethodPost, `{"id":"` + ids[0] + `"}`, 400, nil},
		"empty":        {http.MethodPost, `{"action":"save","text":"  "}`, 400, nil},
		"too long":     {http.MethodPost, `{"action":"save","text":"` + strings.Repeat("长", maxKeptSentence+1) + `"}`, 400, nil},
		"path as id":   {http.MethodPost, `{"action":"drop","id":"../../owner"}`, 400, nil},
		"unknown old":  {http.MethodPost, `{"action":"save","text":"改了","replaces":["` + strings.Repeat("0", 64) + `"]}`, 409, nil},
	} {
		if rec := iconRequest(h, c.method, "/api/proposals", c.body, c.edit); rec.Code != c.code {
			t.Errorf("%s: %d, want %d: %s", name, rec.Code, c.code, rec.Body)
		}
	}
	if ids, _ := proposalIDs(dir); len(ids) != 1 {
		t.Error("a refused request decided something")
	}
	if st, _ := vaultStatsDir(dir, key); st.Total != 1 {
		t.Error("a refused request saved something")
	}
}

// What the AI sends is bounded, stays one line, and must name entries that exist.
func TestProposalLimits(t *testing.T) {
	dir, key, old := proposalRoom(t)
	sess := newMCPSession()
	for name, c := range map[string][]string{
		"too short":    {"好"},
		"too long":     {strings.Repeat("长", maxProposalLen+1)},
		"only a link":  {"（2026-12-25 改定，取代 id:" + old[:12] + "）"},
		"unknown id":   {"改去青岛了", strings.Repeat("0", 12)},
		"short id":     {"改去青岛了", old[:8]},
		"many ids":     {"改去青岛了", old, old, old, old, old, old},
		"not an id":    {"改去青岛了", "../x"},
		"blanks alone": {" \n\t "},
	} {
		if text, refused := propose(t, sess, dir, key, c[0], c[1:]...); !refused || !strings.HasPrefix(text, "Nothing was handed over") {
			t.Errorf("%s: %s", name, text)
		}
	}
	if ids, _ := proposalIDs(dir); len(ids) != 0 {
		t.Fatalf("%d refused proposals wait", len(ids))
	}
	// The same sentence twice is one; line breaks do not survive.
	propose(t, sess, dir, key, "改去青岛了\n（2026-12-25 改定，取代 id:"+old[:12]+"）")
	propose(t, sess, dir, key, "改去青岛了\n（2026-12-25 改定，取代 id:"+old[:12]+"）")
	waiting, err := listProposals(dir, key)
	if err != nil || len(waiting) != 1 || strings.Contains(waiting[0].Text, "\n") || len(waiting[0].Replaces) != 0 {
		t.Fatalf("%+v %v", waiting, err)
	}
	for i := 0; i < mcpSessionMaxProposals; i++ {
		propose(t, sess, dir, key, fmt.Sprintf("第 %d 件事", i))
	}
	if text, refused := propose(t, sess, dir, key, "再来一件事"); !refused || text != mcpProposeEnough {
		t.Errorf("one connection has no end: %s", text)
	}
	for i := 0; i < maxProposals; i++ {
		propose(t, newMCPSession(), dir, key, fmt.Sprintf("另 %d 件事", i))
	}
	if ids, _ := proposalIDs(dir); len(ids) != maxProposals {
		t.Errorf("%d wait, want at most %d", len(ids), maxProposals)
	}
	if text, refused := propose(t, newMCPSession(), dir, key, "满了还来"); !refused || text != mcpProposeFull {
		t.Errorf("a full table must be said: %s", text)
	}
}

// Forgetting an entry also takes the waiting sentence that retells it.
func TestForgetTakesTheWaitingRetelling(t *testing.T) {
	dir, key, old := proposalRoom(t)
	propose(t, newMCPSession(), dir, key, "国庆原来打算去云南，现在改去青岛", old)
	propose(t, newMCPSession(), dir, key, "妈妈对青霉素过敏")
	if n, err := forgetRecord(dir, key, old); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	waiting, err := listProposals(dir, key)
	if err != nil || len(waiting) != 1 || strings.Contains(waiting[0].Text, "云南") {
		t.Fatalf("%+v %v", waiting, err)
	}
}

// An AI often leaves out which entry a change replaces: the page offers the
// closest ones, and the person's tick decides, against the AI too.
func TestThePersonDecidesWhatIsReplaced(t *testing.T) {
	dir, key, old := proposalRoom(t)
	h := newStudioHandler(dir, key, iconTok)
	list := func() []proposalView {
		var got struct{ Items []proposalView }
		if err := json.Unmarshal(iconRequest(h, http.MethodGet, "/api/proposals", "", nil).Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got.Items
	}
	propose(t, newMCPSession(), dir, key, "国庆原来打算去云南，现在改去青岛")
	items := list()
	if len(items) != 1 || len(items[0].Replaces) != 0 || len(items[0].Maybe) != 1 || items[0].Maybe[0].ID != old {
		t.Fatalf("the old plan must be offered, not assumed: %+v", items)
	}
	if rec := iconRequest(h, http.MethodPost, "/api/proposals", `{"action":"save","id":"`+items[0].ID+`","text":"改去青岛","replaces":["`+old+`"]}`, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	if out := mcpSearchText(t, dir, key, "云南", 10); !strings.Contains(out, "CHANGED LATER") {
		t.Fatalf("the tick did not count:\n%s", out)
	}
	// The AI names an entry, the person unticks it.
	propose(t, newMCPSession(), dir, key, "妈妈对青霉素过敏", old)
	if items = list(); len(items) != 1 || len(items[0].Replaces) == 0 {
		t.Fatalf("%+v", items)
	}
	if rec := iconRequest(h, http.MethodPost, "/api/proposals", `{"action":"save","id":"`+items[0].ID+`","text":"妈妈对青霉素过敏","replaces":[]}`, nil); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body)
	}
	if out := mcpSearchText(t, dir, key, "云南", 10); strings.Contains(out, "青霉素") {
		t.Fatalf("replaced against the person's wish:\n%s", out)
	}
}

// What the page cannot show must not be kept either; emoji joiners stay.
func TestProposalKeepsOnlyWhatThePersonCanSee(t *testing.T) {
	dir, key, _ := proposalRoom(t)
	propose(t, newMCPSession(), dir, key, "改去\U000e0041\U000e0042青岛\u202e了\u200b，\U000e0100\U000e0002\u3164一家\U0001f468\u200d\U0001f467去❤\ufe0f\x07")
	got, err := listProposals(dir, key)
	if err != nil || len(got) != 1 || got[0].Text != "改去青岛 了，一家\U0001f468\u200d\U0001f467去❤\ufe0f" {
		t.Fatalf("%q %v", got, err)
	}
}

// The person saw both the old entry and what replaced it, and unticked one.
func TestUntickedEntryStaysAsItIs(t *testing.T) {
	dir, key, old, second := holidayVault(t)
	propose(t, newMCPSession(), dir, key, "云南改到春节再去", old)
	got, err := listProposals(dir, key)
	if err != nil || len(got) != 1 || len(got[0].Replaces) != 2 || got[0].Replaces[1] != second {
		t.Fatalf("both must be offered: %+v %v", got, err)
	}
	if _, err := keepSentence(dir, key, got[0].ID, got[0].Text, []string{old}, time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if snap, err := defaultVaultCache.snapshot(dir, key); err != nil || snap.current(second) != second || snap.current(old) == second {
		t.Errorf("the untick did not count: %v", err)
	}
}

// The page: words typed and ticks made survive a redraw, a refusal is said next
// to its form, the pause button is always there.
func TestStudioKeepsWhatIsBeingTyped(t *testing.T) {
	for _, s := range []string{
		"area.oninput = () => { draft.text = area.value; grow(); note.textContent = ''; };",
		"if (!drafts.has(p.id)) drafts.set(p.id,",
		"if (drafts.has(key)) show(false);",
		"if (!r.ok) { say(U().fail + await r.text());",
		"$('aiTip').hidden = ai.paused === undefined;",
		"replaces: [...ticked] }",
		"$('aiPauseBtn').onclick = () => askAI({ paused: !ai.paused });",
		"decide({ action: 'save', text, replaces: [m.id] }, key,",
	} {
		if !strings.Contains(studioScriptUpdates, s) {
			t.Errorf("missing %q", s)
		}
	}
}
