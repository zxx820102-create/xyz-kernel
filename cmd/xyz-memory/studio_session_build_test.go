package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The version the person has just replaced is still open. Starting the new one
// must open the new one, and leave the other alone.
func TestStartDoesNotReuseAnotherVersion(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer srv.Close()
	dir := t.TempDir()
	writeStudioSession(dir, srv.URL+"/?token=t", "t")
	var out strings.Builder
	if !tryReuseRunningStudio(dir, &out, false) || strings.Contains(out.String(), "另一个版本") {
		t.Fatalf("the same version is reused: %s", out.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, studioSessionFile))
	if err != nil {
		t.Fatal(err)
	}
	for name, old := range map[string]string{
		"a version that wrote no build": strings.Replace(string(raw), `"build":`, `"was":`, 1),
		"another build":                 strings.Replace(string(raw), `"build":"`, `"build":"x`, 1),
	} {
		if err := writePrivateBytes(filepath.Join(dir, studioSessionFile), []byte(old)); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		if tryReuseRunningStudio(dir, &out, false) || !strings.Contains(out.String(), "另一个版本的记忆室还开着") {
			t.Errorf("%s: %s", name, out.String())
		}
	}
	if calls != 3 {
		t.Errorf("%d requests; the running one must only be asked whether it is there", calls)
	}
}
