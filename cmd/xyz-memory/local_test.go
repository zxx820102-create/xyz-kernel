package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeProvenance(t *testing.T) {
	dir := t.TempDir()
	k := filepath.Join(dir, "key")
	if err := initialize(k); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(k)
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, raw string) string {
		t.Helper()
		path := filepath.Join(dir, name+".xyze")
		if err := seal(path, key, []byte(raw)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := put("a", dataset(t, firstID))
	b := put("b", dataset(t, firstID, secondID))
	saved := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	oldA, oldB := saved(a), saved(b)
	dest := filepath.Join(dir, "new.xyze")
	join := func(other string, want error) {
		t.Helper()
		var out bytes.Buffer
		err := run([]string{"merge", "--key", k, "--in", a, "--with", other, "--out", dest}, nil, &out, false, false)
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
		if (want != nil && out.Len() != 0) || (want == nil && out.String() != "2\n") {
			t.Fatal("unexpected output")
		}
	}
	for _, tc := range []struct{ field, before, after string }{
		{"origin", hash, secondID}, {"role", "note", "assistant"}, {"platform", "claude-code", "chatgpt"}, {"text", "演示", "变更"},
	} {
		join(put(tc.field, strings.Replace(dataset(t, firstID), tc.before, tc.after, 1)), errConflict)
	}
	join(put("invalid", "{}"), errFormat)
	join(filepath.Join(dir, "missing.xyze"), errPrivate)
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("published despite conflict")
	}
	join(b, nil)
	join(b, errPublish)
	if !bytes.Equal(oldA, saved(a)) || !bytes.Equal(oldB, saved(b)) {
		t.Fatal("source changed")
	}
	raw, err := openMemory(dest, key)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := decode(raw)
	if err != nil || len(rows) != 2 || rows[0]["id"] != firstID || rows[1]["id"] != secondID {
		t.Fatal("unexpected union")
	}
	if _, err := combine(rows[:1], rows); err != nil {
		t.Fatal(err)
	}
	full := make([]record, maxRecords)
	for i := range full {
		full[i] = record{"id": fmt.Sprintf("%064x", i)}
	}
	if _, err := combine(full, rows); !errors.Is(err, errFormat) {
		t.Fatal("record cap bypassed")
	}
	if _, err := encodeRows([]record{{"text": strings.Repeat("\u2028", maxJSON/6+1)}}); !errors.Is(err, errFormat) {
		t.Fatal("byte cap bypassed")
	}
}

func TestFindPrivateTerminal(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	path := filepath.Join(dir, "a.xyze")
	if err := initialize(key); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := 1; i <= 35; i++ {
		ids = append(ids, fmt.Sprintf("%064x", i))
	}
	source := strings.ReplaceAll(dataset(t, ids...), "演示", "Synth_Example 演示")
	if err := run([]string{"import", "--key", key, "--out", path}, strings.NewReader(source), io.Discard, false, false); err != nil {
		t.Fatal(err)
	}
	args := []string{"find", "--key", key, "--in", path}
	for _, tty := range [][2]bool{{false, true}, {true, false}, {false, false}} {
		if err := run(args, nil, io.Discard, tty[0], tty[1]); !errors.Is(err, errTTY) {
			t.Fatal("redirected find")
		}
	}
	var out bytes.Buffer
	if err := run(args, strings.NewReader("sYnTh_ExaMple\r\n"), &out, true, true); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Contains(strings.ToLower(got), "synth") || strings.Contains(got, "演示") || strings.Contains(got, ids[30]) || !strings.Contains(got, ids[0]+" note claude-code") || strings.Count(got, " note ") != 30 || !strings.HasSuffix(got, "total=35 shown=30\n") {
		t.Fatal("unsafe or wrong search results")
	}
	out.Reset()
	if err := run(args, strings.NewReader("absent\n"), &out, true, true); err != nil || !strings.HasSuffix(out.String(), "total=0 shown=0\n") {
		t.Fatal("expected empty results")
	}
	for _, q := range []string{"", "\n", " \r\n", "a\x1b\n", "x\u202e\n", "\xff\n", strings.Repeat("x", 4097) + "\n"} {
		if err := find(nil, strings.NewReader(q), io.Discard); !errors.Is(err, errQuery) {
			t.Fatal("bad query accepted")
		}
	}
	if _, err := parse(append(args, "--query", "no")); !errors.Is(err, errUsage) {
		t.Fatal("command-line query")
	}
}

func TestImportRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	k, path := filepath.Join(dir, "key"), filepath.Join(dir, "new.xyze")
	args := []string{"import", "--key", k, "--out", path}
	if err := run(args, nil, io.Discard, false, false); !errors.Is(err, errPrivate) {
		t.Fatal("missing key")
	}
	if err := initialize(k); err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"{}", dataset(t), dataset(t, firstID, firstID)} {
		if err := run(args, strings.NewReader(in), io.Discard, false, false); !errors.Is(err, errFormat) {
			t.Fatal("bad import")
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid data published")
	}
}
