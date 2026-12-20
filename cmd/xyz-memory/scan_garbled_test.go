package main

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestScanGarbledListsWithoutDeleting(t *testing.T) {
	f := newForgetFixture(t)
	bad := makeRecord("voice", strings.Repeat("c", 64), "file:small-voice.wav", "note", browserText(fakeWAV()))
	if added, _, _, err := ingestRecordsToDir(f.dir, f.key, []record{bad}, 3); err != nil || added != 1 {
		t.Fatalf("seed garbled: %d %v", added, err)
	}
	before := forgetFiles(t, f.dir)
	var out bytes.Buffer
	if err := run([]string{"scan-garbled", "--key", f.keyPath, "--dir", f.dir}, strings.NewReader(""), &out, false, false); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, "id="+bad["id"]+" source=\"voice\" source_sha256="+bad["source_sha256"]+" fffd=") {
		t.Fatalf("garbled record not listed: %q", got)
	}
	for _, r := range f.rows {
		if strings.Contains(got, r["id"]) {
			t.Fatalf("clean record listed: %q", got)
		}
	}
	if strings.Contains(got, "RIFF") || !strings.Contains(got, "garbled=1 records=4") || !strings.Contains(got, "只列不删") {
		t.Fatalf("unexpected summary or leaked text: %q", got)
	}
	if !reflect.DeepEqual(before, forgetFiles(t, f.dir)) {
		t.Fatal("scan-garbled changed the vault")
	}
}
