package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func setTestHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "my home") // macOS keeps the key under "Application Support"
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	return home
}

func wantKeyNotice(t *testing.T, out string, want bool) {
	t.Helper()
	base, err := defaultMemoryDir()
	if err != nil {
		t.Fatal(err)
	}
	cmd := "xyz-memory key-split --key " + shellQuote(filepath.Join(base, "owner.key"))
	got := strings.Contains(out, "钥匙只在这台电脑上，丢了谁也打不开") && strings.Contains(out, cmd) && strings.Contains(out, "抄 3 份")
	if got != want || strings.Contains(out, "key-split") != want {
		t.Fatalf("key backup notice shown=%v, want %v: %q", got, want, out)
	}
}

// The first remember creates owner.key; say so once, with the backup command.
func TestRememberNewKeyNotice(t *testing.T) {
	setTestHome(t)
	out, err := runOut(t, "remember", "第一条")
	if err != nil || !strings.HasPrefix(out, "已记下 1 条") {
		t.Fatalf("remember: %v %q", err, out)
	}
	wantKeyNotice(t, out, true)
	out, err = runOut(t, "remember", "第二条")
	if err != nil {
		t.Fatal(err)
	}
	wantKeyNotice(t, out, false)
}

// start prints the notice before Studio starts listening; a refused
// address makes it return without serving.
func TestStartNewKeyNotice(t *testing.T) {
	setTestHome(t)
	for i, want := range []bool{true, false} {
		var out bytes.Buffer
		if err := run([]string{"start", "--no-open", "--listen", "192.0.2.1:9"}, strings.NewReader(""), &out, false, false); err == nil {
			t.Fatalf("run %d: non-loopback address accepted", i)
		}
		wantKeyNotice(t, out.String(), want)
	}
}
