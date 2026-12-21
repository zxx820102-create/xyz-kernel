package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = old }()
	fn()
	w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

// Everything in a notice that leads a person to forget must say first that it
// deletes for good, and that remembering the sentence by hand brings it back.
// The command it offers carries this vault's --key and --dir, so a copy-paste
// never reaches another vault.
func checkLeadsToForgetSafely(t *testing.T, f forgetFixture, notice string) {
	t.Helper()
	for _, want := range []string{"vol-restored.xyze", f.rows[1]["id"], "永久删除", "permanently", "remember", "forget " + f.rows[1]["id"] + " --key " + shellQuote(f.keyPath) + " --dir " + shellQuote(f.dir)} {
		if !strings.Contains(notice, want) {
			t.Fatalf("notice lacks %q:\n%s", want, notice)
		}
	}
	if strings.Index(notice, "永久删除") > strings.Index(notice, "forget "+f.rows[1]["id"]) {
		t.Fatalf("the forget command comes before the warning:\n%s", notice)
	}
}

func TestStatsAndSearchNameTheHiddenCopy(t *testing.T) {
	f := newForgetFixture(t)
	f.restoredCopy(t)
	var out bytes.Buffer
	notice := captureStderr(t, func() {
		if err := run([]string{"stats-dir", "--key", f.keyPath, "--dir", f.dir}, nil, &out, false, false); err != nil {
			t.Fatal(err)
		}
	})
	if out.String() != "volumes=2 records=2\n" {
		t.Fatalf("stdout changed: %q", out.String())
	}
	checkLeadsToForgetSafely(t, f, notice)
	out.Reset()
	notice = captureStderr(t, func() {
		args := []string{"search", f.rows[0]["text"], "--key", f.keyPath, "--dir", f.dir}
		if err := run(args, nil, &out, false, true); err != nil {
			t.Fatal(err)
		}
	})
	checkLeadsToForgetSafely(t, f, notice)
	if strings.Contains(out.String(), f.rows[1]["id"]) {
		t.Fatal("search printed the forgotten ID on stdout")
	}
}

// What the AI reads names the volume only: no ID, no path.
func TestMCPNoticeHasNoIDOrPath(t *testing.T) {
	f := newForgetFixture(t)
	f.restoredCopy(t)
	params, _ := json.Marshal(map[string]any{"name": "xyz_memory_stats", "arguments": map[string]string{}})
	resp := handleMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, params)
	data, err := json.Marshal(resp.Result)
	if err != nil || resp.Error != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"vol-restored.xyze", "永久删除"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("MCP stats lacks %q: %s", want, data)
		}
	}
	for _, leak := range []string{f.rows[1]["id"], f.dir, f.keyPath} {
		if strings.Contains(string(data), leak) {
			t.Fatalf("MCP stats leaks %q", leak)
		}
	}
}

func TestUnreadableReceiptIsSaidNotLocked(t *testing.T) {
	f := newForgetFixture(t)
	f.restoredCopy(t)
	if err := os.WriteFile(f.dir+"/forget-receipts.xyze", []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	notice := captureStderr(t, func() {
		if err := run([]string{"stats-dir", "--key", f.keyPath, "--dir", f.dir}, nil, io.Discard, false, false); err != nil {
			t.Fatalf("a damaged receipt locked the vault: %v", err)
		}
	})
	if !strings.Contains(notice, "forget-receipts.xyze") || !strings.Contains(notice, "读不出来") {
		t.Fatalf("no notice: %q", notice)
	}
}
