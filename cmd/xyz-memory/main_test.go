package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var (
	firstID  = strings.Repeat("a", 64)
	secondID = strings.Repeat("b", 64)
	hash     = strings.Repeat("0", 64)
)

func dataset(t *testing.T, ids ...string) string {
	t.Helper()
	rows := []record{}
	for _, id := range ids {
		rows = append(rows, record{"id": id, "source": "claude-code", "source_sha256": hash, "role": "note", "text": "演示 \x1b[1m\u202e" + id[:1], "visibility": "private"})
	}
	raw, err := json.Marshal(map[string]any{"schema": schema, "records": rows})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestVaultRoundTrip(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	path := filepath.Join(dir, "saved.xyze")
	data := dataset(t, firstID, secondID)
	call := func(want error, tty bool, command string, flags ...string) string {
		t.Helper()
		var output bytes.Buffer
		args := append([]string{command, "--key", key}, flags...)
		err := run(args, strings.NewReader(data), &output, false, tty)
		if !errors.Is(err, want) {
			t.Fatalf("%s failed: %v want %v", command, err, want)
		}
		if err != nil && output.Len() != 0 {
			t.Fatal("wrote data despite failure")
		}
		return output.String()
	}
	if call(nil, false, "init-key") != "" {
		t.Fatal("key echoed")
	}
	original, err := loadKey(key)
	if err != nil {
		t.Fatal(err)
	}
	call(errPublish, false, "init-key")
	if after, err := loadKey(key); err != nil || after != original {
		t.Fatal("key overwritten")
	}
	if got := call(nil, false, "import", "--out", path); got != "2\n" {
		t.Fatal("unexpected output")
	}
	before, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(before, []byte("XYZE")) || bytes.Contains(before, []byte("演示")) || bytes.Contains(before, []byte(firstID)) {
		t.Fatal("unexpected container")
	}
	call(errPublish, false, "import", "--out", path)
	if got := call(nil, false, "verify", "--in", path); got != "2\n" {
		t.Fatal("verify leaked data")
	}
	call(errTTY, false, "list", "--in", path)
	call(errTTY, false, "show", "--in", path, "--id", firstID)
	if got := call(nil, true, "list", "--in", path); got != firstID+"\n"+secondID+"\n" {
		t.Fatal("IDs only")
	}
	got := call(nil, true, "show", "--in", path, "--id", firstID)
	if !strings.Contains(got, "演示") || strings.ContainsAny(got, "\x1b\u202e") || strings.Contains(got, secondID) {
		t.Fatal("unsafe or missing text")
	}
	call(errUnknown, true, "show", "--in", path, "--id", hash)
	call(errPublish, false, "drop", "--in", path, "--out", path, "--id", firstID)
	derived := filepath.Join(dir, "derived.xyze")
	if got := call(nil, false, "drop", "--in", path, "--out", derived, "--id", firstID); got != "1\n" {
		t.Fatal("drop count")
	}
	call(errUnknown, true, "show", "--in", derived, "--id", firstID)
	if got := call(nil, true, "list", "--in", derived); got != secondID+"\n" {
		t.Fatal("wrong survivor")
	}
	empty := filepath.Join(dir, "empty.xyze")
	call(nil, false, "drop", "--in", derived, "--out", empty, "--id", secondID)
	if got := call(nil, false, "verify", "--in", empty); got != "0\n" {
		t.Fatal("empty derivative")
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
		t.Fatal("original changed")
	}
	other := original
	other[0] ^= 1
	if _, err = openMemory(path, other); err == nil {
		t.Fatal("wrong key accepted")
	}
	before[len(before)-1] ^= 1
	if err := os.WriteFile(path, before, 0o600); err != nil {
		t.Fatal(err)
	}
	call(errPrivate, false, "verify", "--in", path)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 4 {
		t.Fatal("staging leftovers")
	}
}

func TestStrictRecords(t *testing.T) {
	data := dataset(t, firstID)
	change := func(a, b string) string { return strings.Replace(data, a, b, 1) }
	bad := []string{
		"", data + "{}", data + "x", "{}", data[:len(data)-2], "{", dataset(t, firstID, firstID),
		change("xyz.memory.v1", "xyz.memory.v2"), change("private", "public"),
		change("note", "system"), change(firstID, strings.ToUpper(firstID)), change(hash, "short"),
		change("claude-code", "../file"), change("source_sha256", "SOURCE_sha256"),
		change(`"schema":`, `"schema":"xyz.memory.v1","schema":`),
		change(`"role":`, `"role":"system","role":`), change(`"id":`, `"extra":"value","id":`),
		change(`"records":`, `"records":[],"records":`), change(`"records":`, `"extra":null,"records":`),
		change(`"records":[`, `"records":[false,`), change(`"note"`, `null`),
		change("演示", string([]byte{0xff})), change("演示", strings.Repeat("a", maxText+1)),
	}
	for i, s := range bad {
		if _, err := decode([]byte(s)); err == nil {
			t.Errorf("accepted invalid case %d", i)
		}
	}
	for _, role := range []string{"user", "assistant", "note"} {
		if _, err := decode([]byte(change("note", role))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := decode(make([]byte, maxJSON+1)); err == nil {
		t.Fatal("document cap")
	}
	var raw bytes.Buffer
	raw.WriteString(`{"schema":"xyz.memory.v1","records":[`)
	for i := 0; i <= maxRecords; i++ {
		if i != 0 {
			raw.WriteByte(',')
		}
		fmt.Fprintf(&raw, `{"id":"%064x","source":"s","source_sha256":"%s","role":"user","text":"x","visibility":"private"}`, i, hash)
	}
	raw.WriteString("]}")
	if _, err := decode(raw.Bytes()); err == nil {
		t.Fatal("count cap")
	}
}

func TestPrivateFileChecks(t *testing.T) {
	nul, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer nul.Close()
	if terminal(nul) {
		t.Fatal("null device accepted as terminal")
	}
	dir := t.TempDir()
	key := filepath.Join(dir, "private")
	if _, err := loadKey(key); err == nil {
		t.Fatal("missing key accepted")
	}
	for _, size := range []int{1, 32, 33} {
		if err := os.WriteFile(key, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadKey(key); err == nil {
			t.Fatalf("accepted zero key of size %d", size)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(key, 0o644); err != nil {
			t.Fatal(err)
		}
		if privateFile(key, 33) {
			t.Fatal("broad permissions accepted")
		}
		link := filepath.Join(dir, "link")
		if err := os.Symlink(key, link); err != nil {
			t.Fatal(err)
		}
		if privateFile(link, 33) {
			t.Fatal("symlink accepted")
		}
	}
}

func TestNoClobberConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- initialize(path) }()
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatalf("need one winner: %v %v", a, b)
	}
	if _, err := loadKey(path); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidCLI(t *testing.T) {
	for _, args := range [][]string{nil, {"import"}, {"verify", "--key"}, {"init-key", "--key", ""}, {"bad"}, {"import", "--key", "k", "--key", "k"}, {"verify", "--key", "k", "--in", "open.xyz"}, {"show", "--key", "k", "--in", "p.xyze", "--id", "bad"}, {"import", "--key", "k", "--out", "p.xyze"}} {
		if err := run(args, strings.NewReader(""), io.Discard, true, false); !errors.Is(err, errUsage) {
			t.Fatalf("args=%v, err=%v", args, err)
		}
	}
}
