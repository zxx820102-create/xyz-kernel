package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Saving a forgotten sentence by hand is the owner's new, explicit choice (HOW-WE-DECIDE
// 「忘掉复活」, 12-21 15:3x): it is saved, its deletion receipt row goes away, and the
// owner is told. This holds whether this build or an older one forgot it.
func TestRememberForgottenNoteBringsItBack(t *testing.T) {
	for _, older := range []bool{false, true} {
		f := newForgetFixture(t)
		args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
		out, err := runOut(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		id := strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:])
		if older {
			forgetLikeOlderBuild(t, f, id)
		} else if _, err := forgetRecord(f.dir, f.key, id); err != nil {
			t.Fatal(err)
		}
		other := f.rows[0]["id"]
		if _, err := forgetRecord(f.dir, f.key, other); err != nil {
			t.Fatal(err)
		}
		warn := captureWarn(t)
		out, err = runOut(t, args...)
		if err != nil || !strings.Contains(out, "已记下 1 条") || !strings.Contains(out, "id="+id) {
			t.Fatalf("older=%v remember after forget: %v %q", older, err, out)
		}
		// 候选措辞，待 Zack 定。
		if !strings.Contains(warn.String(), "这句之前忘掉过，现在按你的意思重新记下") {
			t.Fatalf("older=%v no notice: %q", older, warn.String())
		}
		res, err := searchVaultDir(f.dir, f.key, "note to forget", "", 50)
		if err != nil || len(res.Matches) != 1 || len(res.StaleVolumes) != 0 || res.ReceiptsUnreadable {
			t.Fatalf("older=%v saved note: %+v %v", older, res, err)
		}
		if got, err := verifyForgetReceipt(f.dir, f.key, id); err != nil || got {
			t.Fatalf("older=%v receipt row stayed: %v %v", older, got, err)
		}
		if got, err := verifyForgetReceipt(f.dir, f.key, other); err != nil || !got {
			t.Fatalf("older=%v another receipt row was lost: %v %v", older, got, err)
		}
		warn.Reset()
		if _, err := runOut(t, args...); err != nil || warn.Len() != 0 {
			t.Fatalf("older=%v second remember is a plain duplicate: %v %q", older, err, warn.String())
		}
	}
}

// The last forgotten note leaves no receipt at all, not an empty unreadable one.
func TestRememberLastForgottenNoteLeavesNoReceipt(t *testing.T) {
	f := newForgetFixture(t)
	args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "lone", "note"}
	out, err := runOut(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := forgetRecord(f.dir, f.key, strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:])); err != nil {
		t.Fatal(err)
	}
	if _, err := runOut(t, args...); err != nil {
		t.Fatal(err)
	}
	warn := captureWarn(t)
	if _, err := os.Lstat(filepath.Join(f.dir, forgetReceiptFile)); !os.IsNotExist(err) {
		t.Fatalf("the receipt file should be gone: %v", err)
	}
	if res, err := searchVaultDir(f.dir, f.key, "", "", 50); err != nil || res.ReceiptsUnreadable || res.Total != 4 || warn.Len() != 0 {
		t.Fatalf("after the last receipt row went: %+v %v %q", res, err, warn.String())
	}
}

// Saving a forgotten note by hand and then forgetting it again must not turn
// "hidden in every copy" into "hidden only in copies listed from here on": a
// copy taken before the first forget, put back later, stays hidden.
func TestForgetAgainAfterHandSaveStillHidesEarlierCopy(t *testing.T) {
	for _, older := range []bool{false, true} {
		f := newForgetFixture(t)
		args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
		out, err := runOut(t, args...)
		if err != nil {
			t.Fatal(err)
		}
		id := strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:])
		var before []byte
		for _, p := range f.volumes(t) {
			if raw, err := openMemory(p, f.key); err == nil && bytes.Contains(raw, []byte(id)) {
				before, _ = os.ReadFile(p)
			}
		}
		if before == nil {
			t.Fatal("no volume holds the note")
		}
		if older {
			forgetLikeOlderBuild(t, f, id)
		} else if _, err := forgetRecord(f.dir, f.key, id); err != nil {
			t.Fatal(err)
		}
		if _, err := runOut(t, args...); err != nil {
			t.Fatal(err)
		}
		if _, err := forgetRecord(f.dir, f.key, id); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze"), before, 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := searchVaultDir(f.dir, f.key, "note to forget", "", 50)
		if err != nil || len(res.Matches) != 0 || len(res.StaleVolumes) != 1 {
			t.Fatalf("older=%v an earlier copy came back after forget, save, forget: %+v %v", older, res, err)
		}
	}
}

// The Studio note box is the owner typing; a dropped file is a bulk path. Only
// the note box (by_hand) brings a forgotten sentence back, and says so.
func TestStudioImportByHandSavesForgottenNote(t *testing.T) {
	f := newForgetFixture(t)
	out, err := runOut(t, "remember", "--key", f.keyPath, "--dir", f.dir, "a", "studio", "note")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := forgetRecord(f.dir, f.key, strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:])); err != nil {
		t.Fatal(err)
	}
	h := newStudioHandler(f.dir, f.key, "test-token")
	post := func(extra string) string {
		r := httptest.NewRequest("POST", "http://127.0.0.1/api/import", strings.NewReader(`{"source":"text","filename":"note.md","content":"a studio note"`+extra+"}"))
		r.AddCookie(&http.Cookie{Name: studioCookieName, Value: "test-token"})
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://127.0.0.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("import: %d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if got := post(""); !strings.Contains(got, `"added":0`) || !strings.Contains(got, `"blocked_forgotten":1`) || strings.Contains(got, "resaved") {
		t.Fatalf("a dropped file brought it back: %s", got)
	}
	if got := post(`,"by_hand":true`); !strings.Contains(got, `"added":1`) || !strings.Contains(got, `"resaved":1`) {
		t.Fatalf("the note box did not save it again: %s", got)
	}
	if res, err := searchVaultDir(f.dir, f.key, "studio note", "", 50); err != nil || len(res.Matches) != 1 {
		t.Fatalf("saved note: %+v %v", res, err)
	}
	// 候选措辞，待 Zack 定：页面里要有这两句，并且只从笔记框发 by_hand。
	for _, want := range []string{"by_hand", "这句之前忘掉过，现在按你的意思重新记下", "You had forgotten this one before", "blocked_forgotten"} {
		if !strings.Contains(studioScript, want) {
			t.Fatalf("Studio script lacks %q", want)
		}
	}
}

// The volume list damaged or missing while the receipt is fine: every forgotten
// ID falls back to "hidden everywhere", forget refuses, and the notice says how
// to get a re-saved note back (saying it again by hand). Reads never lock up.
func TestForgetDamagedVolumeListHidesEverywhere(t *testing.T) {
	f := newForgetFixture(t)
	args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
	out, err := runOut(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:])
	var before []byte
	for _, p := range f.volumes(t) {
		if raw, err := openMemory(p, f.key); err == nil && bytes.Contains(raw, []byte(id)) {
			before, _ = os.ReadFile(p)
		}
	}
	if _, err := forgetRecord(f.dir, f.key, id); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze")
	if err := os.WriteFile(stale, before, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.dir, forgetVolumesFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	warn := captureWarn(t)
	res, err := searchVaultDir(f.dir, f.key, "", "", 50)
	if err != nil || res.ReceiptsUnreadable || res.Total != 3 || len(res.StaleVolumes) != 1 {
		t.Fatalf("damaged list: %+v %v", res, err)
	}
	statsCLI(t, f)
	stats := dispatchMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, "xyz_memory_stats", "", "", 0, "", "", "")
	// 候选措辞，待 Zack 定。
	for name, text := range map[string]string{"cli": warn.String(), "mcp": fmt.Sprint(stats.Result)} {
		if !strings.Contains(text, "forget-volumes.xyze") || !strings.Contains(text, "remember") || strings.Contains(text, "永久删掉") || strings.Contains(text, "再运行 forget 清掉") {
			t.Fatalf("%s notice: %q", name, text)
		}
	}
	files := forgetFiles(t, f.dir)
	if _, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err == nil || !strings.Contains(err.Error(), "forget-volumes.xyze") {
		t.Fatalf("forget must refuse with an explanation: %v", err)
	}
	if _, err := runOut(t, "forget", f.rows[0]["id"], "--key", f.keyPath, "--dir", f.dir); err == nil || !strings.Contains(err.Error(), "forget-volumes.xyze") {
		t.Fatalf("the forget preview must say so too: %v", err)
	}
	if !reflect.DeepEqual(files, forgetFiles(t, f.dir)) {
		t.Fatal("a refused forget changed the vault")
	}
	var shown bytes.Buffer
	err = run([]string{"show", "--key", f.keyPath, "--in", stale, "--id", id}, nil, &shown, false, true)
	if !errors.Is(err, errUnknown) || strings.Contains(shown.String(), "note to forget") {
		t.Fatalf("show --in on the old copy: %v %q", err, shown.String())
	}
	// Saying it again by hand brings the forgotten note back, list or no list.
	if _, err := runOut(t, args...); err != nil {
		t.Fatal(err)
	}
	if res, err := searchVaultDir(f.dir, f.key, "note to forget", "", 50); err != nil || len(res.Matches) != 1 || res.Total != 4 {
		t.Fatalf("saved again by hand: %+v %v", res, err)
	}
}

// merge --out into the vault folder must not smuggle a forgotten record back
// in through an outside copy: both inputs are checked against that folder's
// receipt and volume list, by the byte fingerprint of the input file.
func TestMergeIntoVaultDropsForgottenCopies(t *testing.T) {
	f := newForgetFixture(t)
	raw, err := os.ReadFile(f.volumes(t)[0])
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "old-copy.xyze")
	if err := os.WriteFile(outside, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	f.cli(t, "--yes")
	live := f.volumes(t)[0]
	merge := func(in, with, out string) {
		t.Helper()
		var buf bytes.Buffer
		if err := run([]string{"merge", "--key", f.keyPath, "--in", in, "--with", with, "--out", out}, nil, &buf, false, false); err != nil {
			t.Fatalf("merge: %v %q", err, buf.String())
		}
	}
	warn := captureWarn(t)
	merge(outside, live, filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze"))
	merge(live, outside, filepath.Join(f.dir, "vol-20991231T000001Z-0badf00e.xyze"))
	if res, err := searchVaultDir(f.dir, f.key, f.rows[1]["text"], "", 50); err != nil || res.Total != 2 || len(res.Matches) != 0 {
		t.Fatalf("merge brought the forgotten record back: %+v %v", res, err)
	}
	if !strings.Contains(warn.String(), "old-copy.xyze") {
		t.Fatalf("no notice naming the copy: %q", warn.String())
	}
	// Out of the vault folder nothing is filtered: the file is the owner's own.
	free := filepath.Join(t.TempDir(), "free.xyze")
	merge(outside, live, free)
	if rows, err := openMemory(free, f.key); err != nil || !bytes.Contains(rows, []byte(f.rows[1]["text"])) {
		t.Fatalf("a merge outside the vault changed: %v", err)
	}
}
