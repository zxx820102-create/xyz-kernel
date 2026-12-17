package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeySplitAndRecover2Of3AllPairsAndErrors(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "owner.key")
	if err := initialize(keyPath); err != nil {
		t.Fatal(err)
	}
	orig, err := loadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	shares, err := splitKey2Of3(orig)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
		got, err := recoverKey2Of3(shares[pair[0]], shares[pair[1]])
		if err != nil || got != orig {
			t.Fatalf("pair %v recovery mismatch: err=%v", pair, err)
		}
	}
	// Duplicate or malformed shares must fail closed.
	for _, bad := range [][2]string{
		{shares[0], shares[0]},
		{"bad", shares[1]},
		{"9-" + strings.Repeat("a", 64), shares[1]},
		{"1-nothex", shares[1]},
		{shares[0], "bad"},
	} {
		if _, err := recoverKey2Of3(bad[0], bad[1]); err == nil {
			t.Fatalf("expected error for bad share pair %v", bad)
		}
	}

	// CLI key-split (refuses non-TTY, succeeds on TTY) + CLI key-recover roundtrip.
	var out bytes.Buffer
	if err := run([]string{"key-split", "--key", keyPath}, bytes.NewReader(nil), &out, false, false); err != errTTY {
		t.Fatalf("non-TTY key-split expected errTTY, got %v", err)
	}
	if err := run([]string{"key-split", "--key", keyPath}, bytes.NewReader(nil), &out, false, true); err != nil {
		t.Fatalf("TTY key-split: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 shares, got %q", out.String())
	}
	s1 := strings.TrimPrefix(lines[0], "share-1: ")
	s3 := strings.TrimPrefix(lines[2], "share-3: ")
	restoredPath := filepath.Join(dir, "restored.key")
	if err := run([]string{"key-recover", "--key", restoredPath, "--s1", s1, "--s2", s3}, bytes.NewReader(nil), &out, false, false); err != nil {
		t.Fatalf("CLI key-recover: %v", err)
	}
	restored, err := loadKey(restoredPath)
	if err != nil || restored != orig {
		t.Fatalf("restored key mismatch: err=%v", err)
	}
	if err := run([]string{"key-recover", "--key", filepath.Join(dir, "bad.key"), "--s1", "bad", "--s2", s3}, bytes.NewReader(nil), &out, false, false); err == nil {
		t.Fatalf("expected error on bad CLI key-recover")
	}
}

func TestPrepareStartPathsIdempotentAndDirectChatGPTClaudeJSON(t *testing.T) {
	base := filepath.Join(t.TempDir(), "user-xyz")
	kp1, vd1, err := prepareStartPaths(base)
	if err != nil {
		t.Fatalf("prepareStartPaths 1: %v", err)
	}
	k1, err := loadKey(kp1)
	if err != nil {
		t.Fatal(err)
	}
	kp2, vd2, err := prepareStartPaths(base)
	if err != nil || kp1 != kp2 || vd1 != vd2 {
		t.Fatalf("prepareStartPaths 2: %v", err)
	}
	k2, err := loadKey(kp2)
	if err != nil || k1 != k2 {
		t.Fatalf("existing key must never be overwritten")
	}

	// Direct ChatGPT conversations.json parsing via parseDirectInput.
	cgJSON := `[{"title":"t1","mapping":{"n1":{"message":{"author":{"role":"user"},"content":{"parts":["hello from chatgpt"]}}},"n2":{"message":{"author":{"role":"assistant"},"content":{"parts":["hi back"]}}},"n3":{"message":{"author":{"role":"system"},"content":{"parts":["ignored"]}}}}}]`
	cgRows, err := parseDirectInput("text", "conversations.json", []byte(cgJSON))
	if err != nil || len(cgRows) != 2 || cgRows[0]["source"] != "chatgpt" {
		t.Fatalf("chatgpt direct parse: %+v %v", cgRows, err)
	}

	// Direct Claude conversations.json parsing (both content blocks and legacy text field).
	clJSON := `{"chat_messages":[{"sender":"human","content":[{"type":"text","text":"hello claude"}]},{"sender":"assistant","text":"warm reply"},{"sender":"system","text":"skip"}]}`
	clRows, err := parseDirectInput("text", "claude.json", []byte(clJSON))
	if err != nil || len(clRows) != 2 || clRows[0]["source"] != "claude" {
		t.Fatalf("claude direct parse: %+v %v", clRows, err)
	}
}
