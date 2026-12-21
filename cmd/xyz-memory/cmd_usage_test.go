package main

import (
	"errors"
	"strings"
	"testing"
)

// K01（walk.sh 12-21）：参数写错时只该打这个命令自己的用法和一句错在哪，不是整页帮助。
func TestUsageErrorIsScopedToTheCommand(t *testing.T) {
	cases := []struct {
		args []string
		want []string // 必须出现
	}{
		{[]string{"forget", "not-an-id"}, []string{"usage: xyz-memory forget ID"}},
		{[]string{"verify", "--in", "a.xyze"}, []string{"usage: xyz-memory verify", "--key"}},
		{[]string{"verify", "--key", "k", "--in"}, []string{"usage: xyz-memory verify", "--in"}},
		{[]string{"verify", "--key", "k", "--in", "a.xyze", "--bogus", "x"}, []string{"usage: xyz-memory verify", "--bogus"}},
		{[]string{"remember", "--bogus", "x"}, []string{"usage: xyz-memory remember", "--bogus"}},
		{[]string{"search", "海", "-n", "0"}, []string{"usage: xyz-memory search"}},
	}
	for _, c := range cases {
		_, err := runOut(t, c.args...)
		if !errors.Is(err, errUsage) {
			t.Fatalf("%v: want a usage error, got %v", c.args, err)
		}
		msg := err.Error()
		for _, w := range c.want {
			if !strings.Contains(msg, w) {
				t.Fatalf("%v: message lacks %q:\n%s", c.args, w, msg)
			}
		}
		// 整页帮助里才有的别的命令，不该出现。
		for _, other := range []string{"init-key", "key-split", "import-dir", "studio --dir"} {
			if strings.Contains(msg, other) {
				t.Fatalf("%v: whole-page help leaked (%q):\n%s", c.args, other, msg)
			}
		}
		if strings.Count(msg, "\n") < 1 || strings.HasPrefix(msg, "usage:") {
			t.Fatalf("%v: want one reason line before the usage:\n%s", c.args, msg)
		}
	}
}

// 不认识的命令仍打整页帮助（用户需要看有哪些命令）。
func TestUnknownCommandStillPrintsWholeHelp(t *testing.T) {
	_, err := runOut(t, "nosuch")
	if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), "init-key") {
		t.Fatalf("unknown command: %v", err)
	}
	if _, err = runOut(t); err != errUsage {
		t.Fatalf("no args: %v", err)
	}
}

func TestScopedUsageUsesTheShortName(t *testing.T) {
	withProgName(t, "xyz")
	_, err := runOut(t, "forget", "not-an-id")
	if got := branded(err.Error()); !strings.Contains(got, "usage: xyz forget ID") || strings.Contains(got, "usage: xyz-memory") {
		t.Fatalf("branded: %q", got)
	}
}
