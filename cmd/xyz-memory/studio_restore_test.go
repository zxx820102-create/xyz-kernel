package main

import (
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Two computers, each with a key of its own: the page brings the memories of one
// into the other. What was forgotten on either side stays forgotten, what is on
// both is stored once, and changes stay tied to what they replace.
func TestStudioBringsInAnotherComputersBackup(t *testing.T) {
	oldDir, oldKey, plan, change := holidayVault(t)
	both := makeRecord("text", zeroSHA, "both", "note", "两边都有的一句")
	secret := makeRecord("text", zeroSHA, "secret", "note", "那台电脑上忘掉的一句")
	gone := makeRecord("text", zeroSHA, "gone", "note", "这台电脑上忘掉的一句")
	if _, _, _, err := ingestRecordsToDir(oldDir, oldKey, []record{both, secret, gone}, 100); err != nil {
		t.Fatal(err)
	}
	if n, err := forgetRecord(oldDir, oldKey, secret["id"]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	backup := iconRequest(newStudioHandler(oldDir, oldKey, iconTok), http.MethodPost, "/api/backup", "{}", nil).Body.String()
	shares, err := splitKey2Of3(oldKey)
	if err != nil {
		t.Fatal(err)
	}

	dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{77}
	if _, _, _, err := ingestRecordsToDir(dir, key, []record{both, gone, makeRecord("text", zeroSHA, "own", "note", "只有这台有的一句")}, 100); err != nil {
		t.Fatal(err)
	}
	if n, err := forgetRecord(dir, key, gone["id"]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	h := newStudioHandler(dir, key, iconTok)
	send := func(body, a, b string, edit func(*http.Request)) (int, string) {
		rec := iconRequest(h, http.MethodPost, "/api/restore", body, func(r *http.Request) {
			r.Header.Set("Content-Type", "application/zip")
			r.Header.Set("X-Share-A", url.PathEscape(a))
			r.Header.Set("X-Share-B", url.PathEscape(b))
			if edit != nil {
				edit(r)
			}
		})
		return rec.Code, rec.Body.String()
	}
	other, err := splitKey2Of3([32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		body, a, b, want string
		code             int
		edit             func(*http.Request)
	}{
		"another key's shares": {backup, other[0], other[1], "打不开这个备份", 400, nil},
		"a typo":               {backup, "1-zz", shares[1], "第 1 份", 400, nil},
		"not a backup":         {"PK\x03\x04 nothing", shares[0], shares[1], "不是记忆室存出来的备份文件", 400, nil},
		"no token":             {backup, shares[0], shares[1], "", 401, func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }},
		"other page":           {backup, shares[0], shares[1], "", 403, func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:9999") }},
		"plain form":           {backup, shares[0], shares[1], "", 400, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }},
	} {
		if code, out := send(c.body, c.a, c.b, c.edit); code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
	if st, _ := vaultStatsDir(dir, key); st.Total != 2 {
		t.Fatalf("a refused backup changed the vault: %d", st.Total)
	}
	// Whole lines, as people copy them, with a full-width colon.
	code, out := send(backup, "Share #3："+shares[2], " share-1: "+shares[0], nil)
	if code != 200 || !strings.Contains(out, `"added":3,"forgotten_here":1,"forgotten_there":true,"may_return":false,"same_key":false,"skipped":1,"unsure_forgotten":0`) {
		t.Fatalf("%d %s", code, out)
	}
	all, err := searchVaultContext(dir, key, searchOpts{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, m := range all.Matches {
		text += m.Text + "\n"
	}
	if !strings.Contains(text, "只有这台有的一句") || !strings.Contains(text, "猫换了粮") || strings.Count(text, "两边都有的一句") != 1 || strings.Contains(text, "忘掉的一句") {
		t.Fatalf("after bringing it in:\n%s", text)
	}
	if snap, err := defaultVaultCache.snapshot(dir, key); err != nil || snap.current(plan) != change {
		t.Error("the change no longer leads from the old plan", err)
	}
	if code, out := send(backup, shares[0], shares[1], nil); code != 200 || !strings.Contains(out, `"added":0`) {
		t.Errorf("a second time adds nothing: %d %s", code, out)
	}
}

// The page asks for a backup until there is one, and says when the last was made.
func TestStudioRemindsOfTheLastBackup(t *testing.T) {
	dir, key, _ := proposalRoom(t)
	h := newStudioHandler(dir, key, iconTok)
	last := func() string { return iconRequest(h, http.MethodGet, "/api/backup", "", nil).Body.String() }
	if got := last(); !strings.Contains(got, `"last":""`) {
		t.Fatal(got)
	}
	iconRequest(h, http.MethodPost, "/api/backup", "{}", nil)
	if got := last(); !strings.Contains(got, `"last":"20`) || !strings.Contains(got, `"shares":""`) {
		t.Fatalf("a backup without the key written down is only half of it: %s", got)
	}
	// Shown is not written down: only two sheets typed back in count.
	iconRequest(h, http.MethodPost, "/api/key/split", "", nil)
	if got := last(); !strings.Contains(got, `"shares":""`) {
		t.Fatalf("the shares were only shown: %s", got)
	}
	shares, err := splitKey2Of3(key)
	if err != nil {
		t.Fatal(err)
	}
	// Written down in groups of four, as people do.
	grouped := regexp.MustCompile(`([0-9a-f]{4})`).ReplaceAllString(shares[1], "$1 ")
	if rec := iconRequest(h, http.MethodPost, "/api/key/verify-recovery", `{"share_a":"`+shares[0]+`","share_b":"`+grouped+`"}`, nil); !strings.Contains(rec.Body.String(), `"matched":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := last(); !strings.Contains(got, `"shares":"20`) {
		t.Fatal(got)
	}
	if rec := iconRequest(h, http.MethodGet, "/api/backup", "", func(r *http.Request) { r.Header.Del("X-XYZ-Memory-Token") }); rec.Code != 401 {
		t.Error("needs the token", rec.Code)
	}
	for _, s := range []string{"!backup ? B().never : sharesMade ? B().last(shortDate(backup)) : B().half", "fetch('/api/restore', { method: 'POST', body: f,", "$('keyWizMsg').textContent = B().restored(await r.json());"} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("missing %q", s)
		}
	}
}
