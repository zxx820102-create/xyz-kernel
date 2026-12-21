package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 三条记录：a 和 c 的前 8 位相同（模拟撞前缀），b 不同。
var (
	idA = "abcdef01" + strings.Repeat("1", 56)
	idB = "abcdef02" + strings.Repeat("2", 56)
	idC = "abcdef01" + strings.Repeat("3", 56)
)

func shortIDFile(t *testing.T, ids ...string) (key, path string, call func(want error, tty bool, command string, flags ...string) string) {
	t.Helper()
	dir := t.TempDir()
	key, path = filepath.Join(dir, "key"), filepath.Join(dir, "v.xyze")
	data := dataset(t, ids...)
	call = func(want error, tty bool, command string, flags ...string) string {
		t.Helper()
		var out bytes.Buffer
		err := run(append([]string{command, "--key", key}, flags...), strings.NewReader(data), &out, false, tty)
		if !errors.Is(err, want) {
			t.Fatalf("%s %v: got %v want %v", command, flags, err, want)
		}
		if err != nil && out.Len() != 0 {
			t.Fatalf("%s wrote data despite failure: %q", command, out.String())
		}
		if err != nil {
			t.Logf("%s %v -> %v", command, flags, err)
		}
		return out.String()
	}
	call(nil, false, "init-key")
	call(nil, false, "import", "--out", path)
	return
}

func TestShowAcceptsTheShortIDSearchShows(t *testing.T) {
	key, path, call := shortIDFile(t, idA, idB, idC)
	for _, ref := range []string{idB[:12], idB[:8], "ID:" + strings.ToUpper(idB[:12]), idB} {
		if got := call(nil, true, "show", "--in", path, "--id", ref); !strings.Contains(got, "id="+idB+" ") || strings.Contains(got, idA) {
			t.Fatalf("show %q: %q", ref, got)
		}
	}
	call(errAmbiguous, true, "show", "--in", path, "--id", idA[:8])
	if err := run([]string{"show", "--key", key, "--in", path, "--id", idA[:8]}, nil, &bytes.Buffer{}, false, true); !strings.Contains(err.Error(), idA) || !strings.Contains(err.Error(), idC) || strings.Contains(err.Error(), idB) {
		t.Fatalf("ambiguous must list exactly the candidates: %v", err)
	}
	call(errUnknown, true, "show", "--in", path, "--id", "abcdef03")
	call(errUsage, true, "show", "--in", path, "--id", "abcdef0")
}

func TestBadIDSaysWhy(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"drop", "--key", "k", "--in", "a.xyze", "--out", "b.xyze", "--id", idA[:12]}, "完整"},
		{[]string{"show", "--key", "k", "--in", "a.xyze", "--id", "abcdef0"}, "8 到 64"},
	} {
		_, err := runOut(t, c.args...)
		if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "init-key") {
			t.Fatalf("%v: %v", c.args, err)
		}
	}
}

// 删除方向保守：drop 仍要完整 ID，短 ID 不行，也不会写出新文件。
func TestDropStillNeedsTheFullID(t *testing.T) {
	_, path, call := shortIDFile(t, idA, idB)
	out := filepath.Join(filepath.Dir(path), "d.xyze")
	call(errUsage, false, "drop", "--in", path, "--out", out, "--id", idB[:12])
	if _, err := os.Stat(out); err == nil {
		t.Fatal("drop wrote a file for a short ID")
	}
	call(nil, false, "drop", "--in", path, "--out", out, "--id", idB)
}

func TestAroundNamesEveryCandidateWhenAmbiguous(t *testing.T) {
	snap := &vaultSnapshot{order: []string{idA, idB, idC}}
	if id, err := resolveAround(snap, idB[:12]); err != nil || id != idB {
		t.Fatalf("%q %v", id, err)
	}
	_, err := resolveAround(snap, idA[:8])
	if !errors.Is(err, errAmbiguous) || !strings.Contains(err.Error(), idA) || !strings.Contains(err.Error(), idC) || strings.Contains(err.Error(), idB) {
		t.Fatalf("around ambiguity: %v", err)
	}
	if _, err = resolveAround(snap, "00000000"); !errors.Is(err, errUnknown) || !strings.Contains(err.Error(), "库里没有这个 ID") {
		t.Fatalf("around unknown: %v", err)
	}
}
