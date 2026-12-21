package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// resurrect copies a volume aside before forget, then puts it back under a
// fresh name, as a restore from a backup or a manual copy would.
func resurrect(t *testing.T, f forgetFixture, run func()) string {
	t.Helper()
	old, err := os.ReadFile(f.volumes(t)[0])
	if err != nil {
		t.Fatal(err)
	}
	run()
	path := filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze")
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mcpSearchText(t *testing.T, f forgetFixture, q string) string {
	t.Helper()
	resp := dispatchMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, "xyz_memory_search", q, "", 10, "", "", "")
	if resp.Error != nil {
		t.Fatalf("mcp search: %v", resp.Error)
	}
	return fmt.Sprint(resp.Result)
}

// Every read path must agree with the receipt: a forgotten record stays
// forgotten even when a pre-forget copy of its volume is put back.
func assertStaysForgotten(t *testing.T, f forgetFixture, gone record) {
	t.Helper()
	marker := gone["text"]
	if s, err := vaultStatsDir(f.dir, f.key); err != nil || s.Total != len(f.rows)-1 {
		t.Fatalf("stats total=%d err=%v, want %d", s.Total, err, len(f.rows)-1)
	}
	if res, err := searchVaultDir(f.dir, f.key, marker, "", 50); err != nil || len(res.Matches) != 0 || res.Total != len(f.rows)-1 {
		t.Fatalf("search resurrected the forgotten record: %+v %v", res.Matches, err)
	}
	if strings.Contains(mcpSearchText(t, f, marker), marker) {
		t.Fatal("mcp search resurrected the forgotten record")
	}
	for name, fn := range map[string]func(string, [32]byte, []string) (string, error){
		"excerpt": buildHandoffExcerpt, "wisdom": buildWisdomCapsule, "failed": buildFailedLessonCapsule,
	} {
		if out, err := fn(f.dir, f.key, []string{gone["id"]}); !errors.Is(err, errUnknown) || strings.Contains(out, marker) {
			t.Fatalf("%s exported the forgotten record: %v", name, err)
		}
	}
	byID, _, _, err := loadAllVolumeRecords(f.dir, f.key)
	if err != nil || byID[gone["id"]] != nil {
		t.Fatalf("loader returned the forgotten record: %v", err)
	}
}

// captureWarn swaps the notice writer for the duration of a test.
func captureWarn(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := warnOut
	warnOut = &buf
	t.Cleanup(func() { warnOut = prev })
	return &buf
}

func statsCLI(t *testing.T, f forgetFixture) string {
	t.Helper()
	var out bytes.Buffer
	if err := run([]string{"stats-dir", "--key", f.keyPath, "--dir", f.dir}, nil, &out, false, false); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestForgetResurrectedVolumeStaysForgotten(t *testing.T) {
	f := newForgetFixture(t)
	gone := f.rows[1]
	stale := resurrect(t, f, func() { f.cli(t, "--yes") })
	if f.cli(t, "--verify-receipt") != receiptResultText(true) {
		t.Fatal("receipt lost")
	}
	assertStaysForgotten(t, f, gone)
	// The hint names the file and the ID to clear; stdout stays parseable.
	warn := captureWarn(t)
	base := filepath.Base(stale)
	if out := statsCLI(t, f); out != "volumes=2 records=2\n" || !strings.Contains(warn.String(), "发现含已忘记内容的旧卷："+base) || !strings.Contains(warn.String(), gone["id"]) {
		t.Fatalf("stats-dir out=%q warn=%q", out, warn.String())
	}
	res, err := searchVaultDir(f.dir, f.key, "", "", 50)
	if err != nil || len(res.StaleVolumes) != 1 || res.StaleVolumes[0].Volume != base || len(res.StaleVolumes[0].IDs) != 1 || res.StaleVolumes[0].IDs[0] != gone["id"] {
		t.Fatalf("search notice: %+v %v", res.StaleVolumes, err)
	}
	// MCP text lands in an AI transcript that forget cannot clean, so it names
	// the volume only: never the ID, which fingerprints the forgotten text.
	sum := sha256.Sum256([]byte(gone["id"]))
	stats := dispatchMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, "xyz_memory_stats", "", "", 0, "", "", "")
	for _, text := range []string{mcpSearchText(t, f, "violet"), fmt.Sprint(stats.Result)} {
		if !strings.Contains(text, base) || strings.Contains(text, gone["id"]) || strings.Contains(text, hex.EncodeToString(sum[:])) {
			t.Fatalf("mcp notice: %q", text)
		}
	}
	// show/list on the stale file itself, inside the vault folder.
	var out bytes.Buffer
	err = run([]string{"show", "--key", f.keyPath, "--in", stale, "--id", gone["id"]}, nil, &out, false, true)
	if !errors.Is(err, errUnknown) || strings.Contains(out.String(), gone["text"]) {
		t.Fatalf("show --in resurrected the forgotten record: %v %q", err, out.String())
	}
	// The preview must not claim the ID is absent: a copy still sits on disk.
	if p := f.cli(t); strings.Contains(p, forgetAbsentPreview) || !strings.Contains(p, filepath.Base(stale)) {
		t.Fatalf("preview hid the stale copy: %q", p)
	}
	f.cli(t, "--yes")
	raw, err := openMemory(stale, f.key)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(gone["text"])) {
		t.Fatal("second forget left the stale copy")
	}
	b, err := openMemory(filepath.Join(f.dir, forgetReceiptFile), f.key)
	if err != nil || bytes.Count(b, []byte("\n")) != 1 {
		t.Fatal("second forget must not add a duplicate receipt")
	}
	assertStaysForgotten(t, f, gone)
	warn.Reset()
	if res, _ = searchVaultDir(f.dir, f.key, "", "", 50); len(res.StaleVolumes) != 0 || statsCLI(t, f) != "volumes=2 records=2\n" || warn.Len() != 0 {
		t.Fatalf("notice stayed after clearing: %q", warn.String())
	}
	raw, _ = json.Marshal(res)
	if bytes.Contains(raw, []byte("stale_volumes")) || bytes.Contains(raw, []byte("receipts_unreadable")) {
		t.Fatal("search JSON changed for a clean vault")
	}
}

// A damaged receipt must not lock the owner out of their vault: reads go on,
// unfiltered, with a notice. forget itself still refuses (see
// TestForgetInvalidReceiptStopsBeforeWriting).
func TestForgetDamagedReceiptStillReadable(t *testing.T) {
	f := newForgetFixture(t)
	resurrect(t, f, func() { f.cli(t, "--yes") })
	path := filepath.Join(f.dir, forgetReceiptFile)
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
	if err != nil || !res.ReceiptsUnreadable || res.Total != 3 || statsCLI(t, f) != "volumes=2 records=3\n" || !strings.Contains(warn.String(), receiptUnreadableNotice) {
		t.Fatalf("damaged receipt: %+v %v %q", res, err, warn.String())
	}
}

// A note saved again after forget is a new volume file, so it stays readable;
// only a byte copy of a volume that forget rewrote is hidden.
func TestForgetThenRememberIsReadable(t *testing.T) {
	f := newForgetFixture(t)
	seed := f.volumes(t)[0]
	var out bytes.Buffer
	args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
	if err := run(args, nil, &out, false, false); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(strings.TrimSpace(out.String()[strings.LastIndex(out.String(), "id="):]), "id=")
	vols := slices.DeleteFunc(f.volumes(t), func(p string) bool { return p == seed })
	old, err := os.ReadFile(vols[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := forgetRecord(f.dir, f.key, id); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze")
	if err := os.WriteFile(stale, old, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run(args, nil, &out, false, false); err != nil || !strings.Contains(out.String(), "已记下 1 条") {
		t.Fatalf("remember after forget: %v %q", err, out.String())
	}
	res, err := searchVaultDir(f.dir, f.key, "note to forget", "", 50)
	if err != nil || res.Total != 4 || len(res.Matches) != 1 {
		t.Fatalf("re-saved note: total=%d matches=%d %v", res.Total, len(res.Matches), err)
	}
	if len(res.StaleVolumes) != 1 || res.StaleVolumes[0].Volume != filepath.Base(stale) {
		t.Fatalf("only the byte copy is stale: %+v", res.StaleVolumes)
	}
	// forget on the stale copy would also delete the note saved again, so the
	// hint must say so, as for IDs forgotten by an older build.
	warn := captureWarn(t)
	statsCLI(t, f)
	stats := dispatchMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, "xyz_memory_stats", "", "", 0, "", "", "")
	if !res.StaleVolumes[0].Unverified || !strings.Contains(warn.String(), "永久删掉") || !strings.Contains(fmt.Sprint(stats.Result), "永久删掉") {
		t.Fatalf("hint lacks the caveat: %+v %q", res.StaleVolumes, warn.String())
	}
}

func TestForgetResurrectedVolumeLegacyReceipt(t *testing.T) {
	f := newForgetFixture(t)
	gone := f.rows[1]
	resurrect(t, f, func() {
		// An older build wrote an unkeyed digest and was then upgraded.
		if _, err := forgetRecord(f.dir, f.key, gone["id"], forgetOptions{noReceipt: true}); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(gone["id"]))
		line := `{"id_sha256":"` + hex.EncodeToString(sum[:]) + `","time":"2026-01-01T00:00:00Z"}` + "\n"
		if err := os.WriteFile(filepath.Join(f.dir, legacyReceiptFile), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	assertStaysForgotten(t, f, gone)
}

// Importing the same export again is an explicit save, as on main.
func TestForgetThenReimportComesBack(t *testing.T) {
	f := newForgetFixture(t)
	f.cli(t, "--yes")
	added, skipped, _, err := ingestRecordsToDir(f.dir, f.key, f.rows, 3)
	if err != nil || added != 1 || skipped != 2 {
		t.Fatalf("re-import: added=%d skipped=%d %v", added, skipped, err)
	}
	if res, err := searchVaultDir(f.dir, f.key, f.rows[1]["text"], "", 50); err != nil || res.Total != 3 || len(res.Matches) != 1 {
		t.Fatalf("re-imported record: %+v %v", res, err)
	}
}

// The list of rewritten volumes is shared by every receipt: a backup taken
// before two forgets matches the first one's list and hides both records.
func TestForgetStaleListIsVaultWide(t *testing.T) {
	f := newForgetFixture(t)
	gone := f.rows[1]
	stale := resurrect(t, f, func() {
		f.cli(t, "--yes")
		if _, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err != nil {
			t.Fatal(err)
		}
	})
	res, err := searchVaultDir(f.dir, f.key, "", "", 50)
	if err != nil || res.Total != 1 || len(res.StaleVolumes) != 1 || len(res.StaleVolumes[0].IDs) != 2 {
		t.Fatalf("backup from before both forgets: %+v %v", res, err)
	}
	// The list holds only keyed tags and file digests, never an ID or text.
	raw, err := openMemory(filepath.Join(f.dir, forgetVolumesFile), f.key)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []record{gone, f.rows[0]} {
		sum := sha256.Sum256([]byte(r["id"]))
		if bytes.Contains(raw, []byte(r["id"])) || bytes.Contains(raw, []byte(r["text"])) || bytes.Contains(raw, []byte(hex.EncodeToString(sum[:]))) {
			t.Fatalf("volume list leaks a forgotten record: %s", raw)
		}
	}
	old, _ := os.ReadFile(stale)
	sum := sha256.Sum256(old)
	if !bytes.Contains(raw, []byte(hex.EncodeToString(sum[:]))) {
		t.Fatal("volume list lacks the rewritten volume")
	}
}

// forgetLikeOlderBuild removes id the way a build without the volume list
// did: plaintext legacy receipt, no list of rewritten volumes.
func forgetLikeOlderBuild(t *testing.T, f forgetFixture, id string) {
	t.Helper()
	if _, err := forgetRecord(f.dir, f.key, id, forgetOptions{noReceipt: true}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(id))
	line := `{"id_sha256":"` + hex.EncodeToString(sum[:]) + `","time":"2026-01-01T00:00:00Z"}` + "\n"
	rf, err := os.OpenFile(filepath.Join(f.dir, legacyReceiptFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer rf.Close()
	if _, err := rf.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

// An older build let a forgotten note be saved again. Its copy cannot be told
// from a restored old volume, so it stays hidden, but every hint that points
// at forget says that forget would now delete it for good.
func TestForgetOlderBuildResavedWarnsBeforeForget(t *testing.T) {
	f := newForgetFixture(t)
	gone := f.rows[1]
	forgetLikeOlderBuild(t, f, gone["id"])
	resaved := filepath.Base(f.extraVolume(t, "20261221T000000Z-0ddba11a", gone))
	const caveat = "永久删掉"
	warn := captureWarn(t)
	statsCLI(t, f)
	res, err := searchVaultDir(f.dir, f.key, "", "", 50)
	if err != nil || len(res.StaleVolumes) != 1 || res.StaleVolumes[0].Volume != resaved || !res.StaleVolumes[0].Unverified {
		t.Fatalf("stale: %+v %v", res.StaleVolumes, err)
	}
	stats := dispatchMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, "xyz_memory_stats", "", "", 0, "", "", "")
	for name, text := range map[string]string{"stats-dir": warn.String(), "mcp": fmt.Sprint(stats.Result), "preview": f.cli(t)} {
		if !strings.Contains(text, resaved) || !strings.Contains(text, caveat) {
			t.Fatalf("%s hint lacks the caveat: %q", name, text)
		}
	}
	if strings.Count(studioScript, "如果这是你 forget 之后自己重新记回的") != 1 || strings.Count(studioScript, "after forgetting it, running forget") != 1 {
		t.Fatal("Studio hint lacks the caveat")
	}
	// A byte copy of a volume this build rewrote needs no caveat.
	g := newForgetFixture(t)
	resurrect(t, g, func() { g.cli(t, "--yes") })
	if res, _ := searchVaultDir(g.dir, g.key, "", "", 50); len(res.StaleVolumes) != 1 || res.StaleVolumes[0].Unverified || strings.Contains(g.cli(t), caveat) {
		t.Fatalf("verified stale copy: %+v", res.StaleVolumes)
	}
}

// remember must not exit 0 when it saved nothing because of an older forget.
func TestForgetOlderBuildRememberFails(t *testing.T) {
	f := newForgetFixture(t)
	args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
	out, err := runOut(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	forgetLikeOlderBuild(t, f, strings.TrimSpace(out[strings.LastIndex(out, "id=")+3:]))
	out, err = runOut(t, args...)
	if !errors.Is(err, errRememberForgotten) || strings.Contains(out, "forget 删过") {
		t.Fatalf("remember after an older forget: %v %q", err, out)
	}
	if s, _ := vaultStatsDir(f.dir, f.key); s.Total != 3 {
		t.Fatalf("total=%d", s.Total)
	}
}

// Following the hint to run forget again on an ID an older build forgot must
// not turn "always hidden" into "hidden only in the copies listed": a still
// older copy put back afterwards stays hidden.
func TestForgetAgainOnOlderBuildIDKeepsHidingEarlierCopies(t *testing.T) {
	f := newForgetFixture(t)
	a, b := f.rows[0], f.rows[1]
	read := func() []byte {
		raw, err := os.ReadFile(f.volumes(t)[0])
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	earliest := read()
	forgetLikeOlderBuild(t, f, b["id"])
	middle := read()
	forgetLikeOlderBuild(t, f, a["id"])
	put := func(name string, raw []byte) {
		if err := os.WriteFile(filepath.Join(f.dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("vol-20991231T000000Z-0badf00d.xyze", middle)
	if _, err := forgetRecord(f.dir, f.key, a["id"]); err != nil {
		t.Fatal(err)
	}
	put("vol-20991231T000001Z-0badf00e.xyze", earliest)
	res, err := searchVaultDir(f.dir, f.key, "", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Matches {
		if m.ID == a["id"] || m.ID == b["id"] {
			t.Fatalf("a forgotten record came back after forgetting it again: %v", m.Text)
		}
	}
	if len(res.StaleVolumes) != 1 || res.StaleVolumes[0].Volume != "vol-20991231T000001Z-0badf00e.xyze" {
		t.Fatalf("the earliest copy should be named: %+v", res.StaleVolumes)
	}
}
