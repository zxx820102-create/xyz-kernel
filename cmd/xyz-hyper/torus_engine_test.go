package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTorusTargetAndFailure(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "")
	root := t.TempDir()
	pkg := filepath.Join(root, "kernel")
	if err := os.Mkdir(pkg, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "go.mod"), "module example.org/torus\n\ngo 1.22\n")
	write(filepath.Join(pkg, "unit.go"), "package unit\nfunc Seen() int{return 1}\nfunc NotSeen() int{return 2}\n")
	test := filepath.Join(pkg, "unit_test.go")
	write(test, "package unit\nimport \"testing\"\nfunc TestUnit(t *testing.T){_ = Seen()}\n")
	profile := filepath.Join(root, "test.cov")
	total, items, err := torusCoverage(pkg, profile)
	if err != nil || total != "50.0%" || len(items) != 1 || items[0].FuncName != "NotSeen" || countZeroCover(items) != 1 {
		t.Fatalf("coverage %s %+v err=%v", total, items, err)
	}
	// A failed test can still leave a valid profile. Never publish it.
	write(test, "package unit\nimport \"testing\"\nfunc TestUnit(t *testing.T){_ = Seen();t.Fail()}\n")
	for _, dir := range []string{pkg, filepath.Join(pkg, "kernel")} {
		if total, items, err := torusCoverage(dir, profile); err == nil || total != "" || items != nil {
			t.Fatalf("published unavailable measurement: %s %+v err=%v", total, items, err)
		}
	}
}
func TestTorusCoverageRequiresEvidence(t *testing.T) {
	const line = "unit.go:2 Seen 100.0%\n"
	const total = "total: (statements) 100.0%\n"
	for _, bad := range []string{"", total, line, line + total + total, "unit.go:2 Seen NaN%\n" + total, "unit.go:2 Seen 150.0%\n" + total, "unreadable\n" + line + total} {
		if _, _, err := parseTorusCoverage(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
