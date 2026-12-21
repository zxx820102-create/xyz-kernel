package main

import (
	"errors"
	"strings"
	"testing"
)

func TestForgetBadIDReasons(t *testing.T) {
	f := newForgetFixture(t)
	vault := []string{"--key", f.keyPath, "--dir", f.dir}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"forget", "abc123"}, "太短"},
		{[]string{"forget", f.rows[1]["id"][:12], "--verify-receipt"}, "完整"},
		{[]string{"forget"}, "没写"},
		{[]string{"forget", f.rows[1]["id"], f.rows[0]["id"]}, "一个 ID"},
		{[]string{"forget", "hello"}, "不像"},
	}
	for _, c := range cases {
		_, err := runOut(t, append(c.args, vault...)...)
		if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "usage: xyz-memory forget ID") || strings.Contains(err.Error(), "init-key") {
			t.Fatalf("%v: want reason %q and the forget usage only, got %v", c.args, c.want, err)
		}
	}
	f.checkViews(t, true)
}
