package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeKeyFile(t *testing.T, dir string, key [32]byte) string {
	t.Helper()
	p := filepath.Join(dir, "k.key")
	if err := writePrivateBytes(p, key[:]); err != nil {
		t.Fatal(err)
	}
	return p
}

func runSearchCmd(t *testing.T, outTTY bool, args ...string) (string, error) {
	t.Helper()
	old := searchLoc
	searchLoc = testTZ
	t.Cleanup(func() { searchLoc = old })
	var out bytes.Buffer
	err := run(append([]string{"search"}, args...), strings.NewReader(""), &out, false, outTTY)
	return out.String(), err
}

func TestParseSearchFlags(t *testing.T) {
	o, err := parseSearch([]string{"番茄", "浇水", "--key", "k", "--dir", "d", "-n", "7", "-c", "30", "--from", "2026-11-01", "--to", "2026-11-30", "--source", "text"})
	sa := o.sa
	if err != nil || sa.query != "番茄 浇水" || o.key != "k" || o.dir != "d" || sa.limit != 7 || sa.context != 30 || sa.from != "2026-11-01" || sa.to != "2026-11-30" || sa.source != "text" {
		t.Fatalf("%+v %v", o, err)
	}
	o, err = parseSearch([]string{"--around", "abcd1234", "-k", "3"})
	if err != nil || o.sa.around != "abcd1234" || o.sa.k != 3 || o.sa.context != defaultContext {
		t.Fatalf("%+v %v", o, err)
	}
	o, err = parseSearch([]string{"--context", "0", "x"})
	if err != nil || o.sa.context != 0 {
		t.Fatalf("--context 0 means whole text: %+v %v", o, err)
	}
	for _, bad := range [][]string{
		{}, {"--key", "k", "x"}, {"x", "--dir", "d"}, {"x", "-n", "abc"}, {"x", "-n", "-1"}, {"x", "-c", "-5"}, {"x", "--nope"},
		{"x", "--around", "abcd1234"}, {"--around", "abcd1234", "--from", "2026-11-01"}, {"-k", "3"}, {"x", "-n"},
	} {
		if _, err := parseSearch(bad); err == nil {
			t.Fatalf("%v must be refused", bad)
		}
	}
	// "--" 之后全是词，哪怕长得像参数。
	if o, err := parseSearch([]string{"--", "--around"}); err != nil || o.sa.query != "--around" {
		t.Fatalf("%+v %v", o, err)
	}
}

func TestSearchCommandShowsContextAndHighlight(t *testing.T) {
	dir, key, _ := datedVault(t)
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	out, err := runSearchCmd(t, true, "番茄", "--key", kp, "--dir", dir, "-c", "4")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"【番茄】", "：【番茄】种下去", "2026-11-05 18:00", "时间不明", "4 条"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestSearchCommandDateWindowAndHonestNote(t *testing.T) {
	dir, key, _ := datedVault(t)
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	out, err := runSearchCmd(t, true, "--month", "2026-12", "--key", kp, "--dir", dir)
	if err != nil || !strings.Contains(out, "跨月夜里") || strings.Contains(out, "十一月初") {
		t.Fatalf("北京时间 12 月只有跨月那一条：%v\n%s", err, out)
	}
	if !strings.Contains(out, "没有时间") || !strings.Contains(out, "入库") {
		t.Fatalf("must say undated records were left out and what the time means:\n%s", out)
	}
	if _, err := runSearchCmd(t, true, "x", "--from", "2026-13-40", "--key", kp, "--dir", dir); err == nil {
		t.Fatal("bad date must be an error, not an empty result")
	}
}

func TestSearchCommandAroundMarksSelf(t *testing.T) {
	dir, key, ids := datedVault(t)
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	id := ids["十一月下旬：番茄开花"]
	out, err := runSearchCmd(t, true, "--around", id[:12], "-k", "1", "--key", kp, "--dir", dir)
	if err != nil || strings.Count(out, "▶ [") != 1 {
		t.Fatalf("%v\n%s", err, out)
	}
	if i, j, k := strings.Index(out, "十一月初"), strings.Index(out, "番茄开花"), strings.Index(out, "湖边"); !(i < j && j < k) {
		t.Fatalf("not in time order:\n%s", out)
	}
	if _, err := runSearchCmd(t, true, "--around", "00000000", "--key", kp, "--dir", dir); !errors.Is(err, errUnknown) {
		t.Fatalf("unknown id: %v", err)
	}
}

// 和 show / list / find 一样：解密后的字只往终端写，不往管道写。
func TestSearchCommandNeedsTerminal(t *testing.T) {
	dir, key, _ := datedVault(t)
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	out, err := runSearchCmd(t, false, "番茄", "--key", kp, "--dir", dir)
	if !errors.Is(err, errTTY) || out != "" {
		t.Fatalf("%v %q", err, out)
	}
}

// 终端控制字符不能借搜索结果钻进用户的终端（show 用 %q 同理）。
func TestSearchCommandNeutralisesTerminalEscapes(t *testing.T) {
	dir, key, _ := datedVault(t)
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	rows := []record{makeRecord("text", zeroSHA, "esc", "note", "坏字\x1b[31m红色\x1b]0;标题\x07 番茄 \x9b2J")}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 10); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"20", "0"} {
		out, err := runSearchCmd(t, true, "番茄", "--key", kp, "--dir", dir, "-c", c)
		if err != nil || !strings.Contains(out, "坏字") {
			t.Fatalf("%v\n%q", err, out)
		}
		for _, r := range strings.ReplaceAll(out, "\n", "") {
			if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
				t.Fatalf("control character %q reached the terminal: %q", r, out)
			}
		}
	}
}

func TestSearchCommandOnEveryOldVault(t *testing.T) {
	for _, name := range compatFixtures {
		t.Run(name, func(t *testing.T) {
			dir, key, _ := stageCompatFixture(t, name)
			kp := writeKeyFile(t, filepath.Dir(dir), key)
			out, err := runSearchCmd(t, true, "番茄", "--key", kp, "--dir", dir, "-c", "6")
			if err != nil || !strings.Contains(out, "【番茄】") || strings.Contains(out, compatForgetTag) {
				t.Fatalf("%v\n%s", err, out)
			}
			if _, err := os.Stat(kp); err != nil {
				t.Fatal(err)
			}
			out, err = runSearchCmd(t, true, compatForgetTag, "--key", kp, "--dir", dir)
			if err != nil || strings.Contains(out, compatForgetTag+"】") {
				t.Fatalf("forgotten record shown: %v\n%s", err, out)
			}
		})
	}
}

func TestSearchHelpExists(t *testing.T) {
	got, err := runOut(t, "help", "search")
	if err != nil || !strings.Contains(got, "--around") || !strings.Contains(got, "--month") {
		t.Fatalf("%v %q", err, got)
	}
	if full, _ := runOut(t, "help"); !strings.Contains(full, "\n  search ") {
		t.Fatal("search missing from the main usage")
	}
	if got2, err := runOut(t, "search", "--help"); err != nil || got2 != got {
		t.Fatalf("%v %q", err, got2)
	}
}

// 主线 PR #27 之后：第一次用默认库就创建了钥匙时，search 和 remember 一样要提醒本人备份（只提醒这一次）。
func TestSearchTellsAboutNewKeyOnce(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	runTTY := func() (string, error) {
		var b bytes.Buffer
		err := run([]string{"search", "番茄"}, strings.NewReader(""), &b, false, true)
		return b.String(), err
	}
	out, err := runTTY()
	if err != nil || !strings.Contains(out, "刚生成了一把新钥匙") {
		t.Fatalf("first search on a fresh machine must tell about the new key: %v\n%s", err, out)
	}
	out, err = runTTY()
	if err != nil || strings.Contains(out, "新钥匙") {
		t.Fatalf("second search must not repeat the notice: %v\n%s", err, out)
	}
}
