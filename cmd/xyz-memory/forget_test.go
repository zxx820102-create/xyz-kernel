package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type forgetFixture struct {
	keyPath, dir string
	key          [32]byte
	rows         []record
}

func newForgetFixture(t *testing.T) forgetFixture {
	t.Helper()
	kp, dir, _, err := prepareStartPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	rows := []record{
		makeRecord("text", hash, "first", "note", "violet mountains"),
		makeRecord("text", hash, "middle", "note", "cobaltmemoryforgetmarker"),
		makeRecord("text", hash, "last", "note", "a quiet morning"),
	}
	if added, _, n, err := ingestRecordsToDir(dir, key, rows, 3); err != nil || n != 1 || added != 3 {
		t.Fatalf("seed three in one volume: %d/%d %v", added, n, err)
	}
	return forgetFixture{kp, dir, key, rows}
}

func (f forgetFixture) cli(t *testing.T, flags ...string) string {
	t.Helper()
	var out bytes.Buffer
	args := []string{"forget", f.rows[1]["id"], "--key", f.keyPath, "--dir", f.dir}
	err := run(append(args, flags...), strings.NewReader(""), &out, false, false)
	if err != nil && !(errors.Is(err, errForgetPending) && !slices.Contains(flags, "--yes")) {
		t.Fatalf("forget %v: %v", flags, err)
	}
	return out.String()
}

func (f forgetFixture) volumes(t *testing.T) []string {
	t.Helper()
	paths, err := listVaultVolumes(f.dir)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no live volume: %v", err)
	}
	return paths
}

func forgetFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !e.IsDir() {
			files[path], err = os.ReadFile(path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestForgetVolumeAndReceipt(t *testing.T) {
	f := newForgetFixture(t)
	id := f.rows[1]["id"]
	old := forgetFiles(t, f.dir)
	vol := f.volumes(t)[0]
	file, err := os.Open(vol)
	if err != nil {
		t.Fatal(err)
	}
	before, err := file.Stat() // Capture the file identity before replacing its name on Windows too.
	if file.Close() != nil || err != nil {
		t.Fatal("could not stat the original volume")
	}
	f.checkViews(t, true)
	preview := f.cli(t)
	if !strings.Contains(preview, id) || !strings.Contains(preview, "这条记忆会从本机删除，无法恢复") || strings.Contains(preview, f.rows[1]["text"]) {
		t.Fatal("preview should identify the record and warn without printing the body")
	}
	if !reflect.DeepEqual(old, forgetFiles(t, f.dir)) {
		t.Fatal("preview wrote to the vault")
	}
	f.checkViews(t, true)
	if f.cli(t, "--yes") != forgetResultText(1, true) {
		t.Fatal("expected one logical deletion")
	}
	after := forgetFiles(t, f.dir)
	info, err := os.Lstat(vol)
	if err != nil || os.SameFile(info, before) || !privateFile(vol, maxCapsule) {
		t.Fatalf("expected private replacement of the original volume: %v", err)
	}
	f.checkViews(t, false)
	f.checkDisk(t, old[vol], after)
	f.checkReceipt(t)
	if f.cli(t, "--yes") != forgetResultText(0, true) || f.cli(t) != forgetAbsentPreview+"\n" {
		t.Fatal("a forgotten ID should be absent on repeat and preview")
	}
	if !reflect.DeepEqual(after, forgetFiles(t, f.dir)) {
		t.Fatal("repeat changed volume or receipt")
	}
}

func (f forgetFixture) checkReceipt(t *testing.T) {
	t.Helper()
	path := filepath.Join(f.dir, "forget-receipts.xyze")
	raw, err := openMemory(path, f.key)
	var receipt map[string]string
	if err != nil || !privateFile(path, maxJSON) || json.Unmarshal(raw, &receipt) != nil || len(receipt) != 2 {
		t.Fatal("expected one private receipt with exactly two fields")
	}
	if receipt["id_hmac_sha256"] != testReceiptMAC(f.key, "id", f.rows[1]["id"]) {
		t.Fatal("wrong keyed ID tag")
	}
	if _, err := time.Parse(time.RFC3339Nano, receipt["time"]); err != nil {
		t.Fatal(err)
	}
}

func containsOldBlock(old, b []byte) bool {
	// XYZE has 40 bytes of framing and a 12-byte nonce. Probe only the old
	// encrypted payload, excluding the authentication tag.
	ciphertext := old[52 : len(old)-16]
	for start := 0; start+32 <= len(ciphertext); start += 32 {
		if bytes.Contains(b, ciphertext[start:start+32]) {
			return true
		}
	}
	return false
}

func (f forgetFixture) checkDisk(t *testing.T, old []byte, files map[string][]byte) {
	t.Helper()
	if len(old) < 100 || !containsOldBlock(old, old) {
		t.Fatal("no positive ciphertext control")
	}
	for path, b := range files {
		if bytes.Contains(b, []byte(f.rows[1]["text"])) || bytes.Contains(b, []byte(f.rows[1]["id"])) {
			t.Fatalf("plaintext or ID in %s", filepath.Base(path))
		}
		if containsOldBlock(old, b) {
			t.Fatalf("old ciphertext block in %s", filepath.Base(path))
		}
	}
	var got []record
	for _, p := range f.volumes(t) {
		raw, err := openMemory(p, f.key)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, rows...)
	}
	if !reflect.DeepEqual(got, []record{f.rows[0], f.rows[2]}) {
		t.Fatal("expected the two original neighbors, unchanged and in order")
	}
}

func (f forgetFixture) checkViews(t *testing.T, present bool) {
	t.Helper()
	target := f.rows[1]
	res, err := searchVaultDir(f.dir, f.key, target["text"], "", 20)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range res.Matches {
		if m.ID == target["id"] {
			found = true
		}
	}
	if found != present {
		t.Fatalf("search present=%v", found)
	}
	ids := []string{f.rows[0]["id"], target["id"], f.rows[2]["id"]}
	for _, export := range []func(string, [32]byte, []string) (string, error){buildHandoffExcerpt, buildWisdomCapsule, buildFailedLessonCapsule} {
		text, err := export(f.dir, f.key, ids)
		if err != nil || strings.Contains(text, target["text"]) != present || !strings.Contains(text, f.rows[0]["text"]) || !strings.Contains(text, f.rows[2]["text"]) {
			t.Fatalf("incorrect selection export, want present=%v: %v", present, err)
		}
	}
	params, _ := json.Marshal(map[string]any{"name": "xyz_memory_search", "arguments": map[string]string{"query": target["text"]}})
	resp := handleMCPToolCall(newMCPSession(), f.dir, f.key, "", 1, params)
	data, err := json.Marshal(resp.Result)
	if err != nil || resp.Error != nil || bytes.Contains(data, []byte(target["text"])) != present {
		t.Fatalf("incorrect MCP search, want present=%v", present)
	}
}
