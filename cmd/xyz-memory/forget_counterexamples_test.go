package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 反例库 forget-resurrect.tsv 里「已挡」的复活探针，每一条一个子测试。
// 都不开并行：并发的先后顺序会盖住真口子（F25）。
func TestForgetResurrectionCounterexamples(t *testing.T) {
	put := func(t *testing.T, f forgetFixture, name string, raw []byte, mtime time.Time) string {
		t.Helper()
		p := filepath.Join(f.dir, name)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if !mtime.IsZero() {
			if err := os.Chtimes(p, mtime, mtime); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	// forgetA backs the volume up, forgets rows[1] and returns the backup.
	forgetA := func(t *testing.T) (forgetFixture, []byte) {
		f := newForgetFixture(t)
		raw, err := os.ReadFile(f.volumes(t)[0])
		if err != nil {
			t.Fatal(err)
		}
		f.cli(t, "--yes")
		return f, raw
	}
	const future, past = "vol-20991231T000000Z-0badf00d.xyze", "vol-19990101T000000Z-0badf00e.xyze"
	cases := []struct {
		name  string
		files []string // names the backup is put back under; "" = the live volume's own name
		mtime time.Time
		stale int
	}{
		{"F1 renamed into the future", []string{future}, time.Time{}, 1},
		{"F1 renamed into the past", []string{past}, time.Time{}, 1},
		{"F2 original name overwritten", []string{""}, time.Time{}, 1},
		{"F3 two copies at once", []string{future, past}, time.Time{}, 2},
		{"F4 mtime in 2030", []string{future}, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), 1},
		{"F4 mtime in 1999", []string{future}, time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, raw := forgetA(t)
			for _, n := range c.files {
				if n == "" {
					n = filepath.Base(f.volumes(t)[0])
				}
				put(t, f, n, raw, c.mtime)
			}
			res, err := searchVaultDir(f.dir, f.key, f.rows[1]["text"], "", 50)
			if err != nil || len(res.Matches) != 0 || res.Total != 2 || len(res.StaleVolumes) != c.stale {
				t.Fatalf("the forgotten record came back: %+v %v", res, err)
			}
			if strings.Contains(mcpSearchText(t, f, f.rows[1]["text"]), f.rows[1]["text"]) {
				t.Fatal("mcp search handed it to the AI")
			}
		})
	}
	t.Run("F5 mixed with a note saved after forget", func(t *testing.T) {
		f, raw := forgetA(t)
		if _, err := runOut(t, "remember", "--key", f.keyPath, "--dir", f.dir, "a", "fresh", "sentence"); err != nil {
			t.Fatal(err)
		}
		put(t, f, future, raw, time.Time{})
		if res, err := searchVaultDir(f.dir, f.key, "fresh sentence", "", 50); err != nil || len(res.Matches) != 1 || res.Total != 3 {
			t.Fatalf("the new note must stay readable: %+v %v", res, err)
		}
		if res, _ := searchVaultDir(f.dir, f.key, f.rows[1]["text"], "", 50); len(res.Matches) != 0 {
			t.Fatal("the forgotten record came back beside a new volume")
		}
	})
	t.Run("F8 backup.xyze inside the vault folder", func(t *testing.T) {
		f, raw := forgetA(t)
		p := put(t, f, "backup.xyze", raw, time.Time{})
		var out bytes.Buffer
		err := run([]string{"show", "--key", f.keyPath, "--in", p, "--id", f.rows[1]["id"]}, nil, &out, false, true)
		if !errors.Is(err, errUnknown) || strings.Contains(out.String(), f.rows[1]["text"]) {
			t.Fatalf("show --in on the backup: %v %q", err, out.String())
		}
	})
	t.Run("F9 merge --with an old volume", func(t *testing.T) {
		f, raw := forgetA(t)
		old := put(t, f, future, raw, time.Time{})
		out := filepath.Join(t.TempDir(), "merged.xyze")
		var buf bytes.Buffer
		warn := captureWarn(t)
		if err := run([]string{"merge", "--key", f.keyPath, "--in", f.volumes(t)[0], "--with", old, "--out", out}, nil, &buf, false, false); err != nil {
			t.Fatal(err)
		}
		merged, err := openMemory(out, f.key)
		if err != nil || bytes.Contains(merged, []byte(f.rows[1]["text"])) || !strings.Contains(warn.String(), future) {
			t.Fatalf("merge carried the forgotten record or stayed silent: %v %q", err, warn.String())
		}
	})
}

// F13、F17：忘记之后亲手记回同一句，读得到；清单之后丢了也一样读得到。
func TestForgetThenRememberStaysReadableWithoutList(t *testing.T) {
	f := newForgetFixture(t)
	args := []string{"remember", "--key", f.keyPath, "--dir", f.dir, "a", "note", "to", "forget"}
	id, _, _ := rememberByHand(t, f)
	if _, err := forgetRecord(f.dir, f.key, id); err != nil {
		t.Fatal(err)
	}
	if _, err := runOut(t, args...); err != nil {
		t.Fatalf("saving it again by hand must work: %v", err)
	}
	moveListAside(t, f)
	if res, err := searchVaultDir(f.dir, f.key, "note to forget", "", 50); err != nil || len(res.Matches) != 1 {
		t.Fatalf("the note saved again must stay readable without the list: %+v %v", res.Matches, err)
	}
	if _, err := runOut(t, args...); err != nil {
		t.Fatalf("a second save without the list: %v", err)
	}
}

// F25：复活类探针不许并行，并发的先后会盖住真口子。
func TestForgetProbesNeverRunInParallel(t *testing.T) {
	files, _ := filepath.Glob("forget_*_test.go")
	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if name != "forget_counterexamples_test.go" && bytes.Contains(raw, []byte("t.Para"+"llel()")) {
			t.Fatalf("%s runs a forget probe in parallel", name)
		}
	}
}
