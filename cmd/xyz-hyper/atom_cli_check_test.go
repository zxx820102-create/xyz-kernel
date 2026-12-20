package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// REVIEW-ATOM1-2 (claude-drain rev2): atom check printed the full Formula, so self/deny, forget-now and
// expired atoms showed their From/To text on the terminal. Check now prints only ID, ok and bond strength.
func TestAtomCLICheckPrintsNoContent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "atoms.jsonl")
	writeAtomLines(t, p,
		`{"id":"m1","from":"bob","to":"私密：bob 的诊断记录","relation":"未知","nature":"假说","author":"bob","consent":{"visibility":"self","pass":"deny","retain":"forever"}}`,
		`{"id":"m2","from":"carol","to":"已要求立刻忘掉的内容","relation":"未知","nature":"假说","author":"carol","consent":{"visibility":"public","pass":"allow","retain":"forget-now"}}`,
		`{"id":"m3","from":"dave","to":"过期内容","relation":"未知","nature":"假说","author":"dave","consent":{"visibility":"public","pass":"allow","retain":"until 2020-01-01"}}`,
		`{"id":"m4","from":"erin","to":"公开内容","relation":"未知","nature":"假说","author":"erin","consent":{"visibility":"public","pass":"allow","retain":"forever"}}`)
	out := captureStdout(t, func() error { return runAtomCheck(p) })
	for _, s := range []string{"私密：bob 的诊断记录", "已要求立刻忘掉的内容", "过期内容", "公开内容", "bob", "carol", "dave", "erin"} {
		if strings.Contains(out, s) {
			t.Errorf("atom check printed %q: %q", s, out)
		}
	}
	for _, id := range []string{"m1", "m2", "m3", "m4"} {
		if !strings.Contains(out, `"`+id+`" ok`) {
			t.Errorf("atom check output lacks %q ok: %q", id, out)
		}
	}
}
