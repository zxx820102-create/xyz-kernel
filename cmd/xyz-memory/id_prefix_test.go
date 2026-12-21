package main

import (
	"errors"
	"strings"
	"testing"
)

func padID(prefix string) string { return prefix + strings.Repeat("0", 64-len(prefix)) }

// K01：search 显示的 id:xxxxxxxxxxxx 是短 ID；解析必须「只有唯一一条才认」。
func TestResolveIDPrefix(t *testing.T) {
	a, b, c := padID("aaaaaaaa1"), padID("aaaaaaaa2"), padID("bbbb1111")
	ids := []string{a, b, c}
	if got, err := resolveIDPrefix(ids, "bbbb1111"); err != nil || got != c {
		t.Fatalf("unique prefix: %q %v", got, err)
	}
	if got, err := resolveIDPrefix(ids, " ID:BBBB1111 "); err != nil || got != c {
		t.Fatalf("copied from search with id: and capitals: %q %v", got, err)
	}
	if got, err := resolveIDPrefix(ids, a); err != nil || got != a {
		t.Fatalf("full id: %q %v", got, err)
	}
	_, err := resolveIDPrefix(ids, "aaaaaaaa")
	var amb *idAmbiguous
	if !errors.Is(err, errAmbiguous) || !errors.As(err, &amb) || len(amb.cands) != 2 || !strings.Contains(err.Error(), a) || !strings.Contains(err.Error(), b) {
		t.Fatalf("ambiguous must name every candidate: %v", err)
	}
	for _, ref := range []string{"cccc2222", padID("cccc"), "bbbb111", "zzzzzzzz", "", "bbbb 1111"} {
		if got, err := resolveIDPrefix(ids, ref); got != "" || !errors.Is(err, errUnknown) {
			t.Fatalf("%q must resolve to nothing: %q %v", ref, got, err)
		}
	}
}

func TestTextHead(t *testing.T) {
	if got := textHead("短", 40); got != "短" {
		t.Fatal(got)
	}
	long := strings.Repeat("字", 50)
	if got := textHead(long, 40); got != strings.Repeat("字", 40)+"…" {
		t.Fatal(got)
	}
	if got := textHead("a\x1b[31mred\nline", 40); strings.ContainsAny(got, "\x1b\n") {
		t.Fatalf("control characters must not reach the terminal: %q", got)
	}
}
