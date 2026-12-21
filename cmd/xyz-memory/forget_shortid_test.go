package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// 活的记录和已删过的旧副本同前缀：算「不止一条」，什么都不删。
func TestForgetPrefixCountsHiddenCopiesAsAmbiguous(t *testing.T) {
	live, gone := padID("abcdef012"), padID("abcdef013")
	snap := &vaultSnapshot{byID: map[string]record{live: {"id": live}}, hidden: map[string][]string{gone: {"vol-old.xyze"}}}
	var out bytes.Buffer
	id, proceed, err := resolveForgetRef(snap, options{id: "abcdef01", outTTY: true}, &out)
	if proceed || id != "" || !errors.Is(err, errAmbiguous) {
		t.Fatalf("want ambiguous and no id, got %q %v %v", id, proceed, err)
	}
	if !strings.Contains(out.String(), live) || !strings.Contains(out.String(), gone) {
		t.Fatalf("candidates not listed:\n%s", out.String())
	}
}

func TestForgetAcceptsTheShortIDSearchShows(t *testing.T) {
	f := newForgetFixture(t)
	id := f.rows[1]["id"]
	short := id[:12]
	base := []string{"forget", short, "--key", f.keyPath, "--dir", f.dir}
	out, err := runOut(t, base...)
	if !errors.Is(err, errForgetPending) || !strings.Contains(out, id) {
		t.Fatalf("preview must name the full ID and not delete: %v\n%s", err, out)
	}
	f.checkViews(t, true)
	if out, err = runOut(t, append(base, "--yes")...); err != nil || !strings.Contains(out, id) || !strings.Contains(out, "已删除 1 条") {
		t.Fatalf("--yes: %v\n%s", err, out)
	}
	f.checkViews(t, false)
}

func TestForgetShortIDNotFoundDeletesNothing(t *testing.T) {
	f := newForgetFixture(t)
	for _, extra := range [][]string{nil, {"--yes"}} {
		args := append([]string{"forget", "deadbeef0000", "--key", f.keyPath, "--dir", f.dir}, extra...)
		out, err := runOut(t, args...)
		if err != nil || !strings.Contains(out, "库里没有这个 ID") || !strings.Contains(out, "什么都没删") {
			t.Fatalf("%v: %v %q", extra, err, out)
		}
		f.checkViews(t, true)
	}
}

// ②：预览要让人认出删的是哪条。原文开头只在终端里给（和 show、search 同一条隐私规矩）。
func TestForgetPreviewShowsTextHeadOnlyOnATerminal(t *testing.T) {
	f := newForgetFixture(t)
	id, text := f.rows[1]["id"], f.rows[1]["text"]
	args := []string{"forget", id[:12], "--key", f.keyPath, "--dir", f.dir}
	var out bytes.Buffer
	if err := run(args, strings.NewReader(""), &out, false, true); !errors.Is(err, errForgetPending) || !strings.Contains(out.String(), id) || !strings.Contains(out.String(), "开头：「"+text+"」") {
		t.Fatalf("terminal preview: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := run(args, strings.NewReader(""), &out, false, false); !errors.Is(err, errForgetPending) || strings.Contains(out.String(), text) || !strings.Contains(out.String(), "终端") {
		t.Fatalf("piped preview must keep the text back and say why: %v\n%s", err, out.String())
	}
}
