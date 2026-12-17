package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildOnboardReportLiveRepo(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	rep := BuildOnboardReport(repoRoot)

	if !rep.ZeroExternalDeps {
		t.Fatalf("expected zero external deps in go.mod")
	}
	if rep.KernelGoFiles < 50 {
		t.Fatalf("expected >=50 kernel Go files, got %d", rep.KernelGoFiles)
	}
	if rep.KernelExportedFuncs < 100 {
		t.Fatalf("expected >=100 exported kernel funcs, got %d", rep.KernelExportedFuncs)
	}
	if rep.DoctorFindings != 0 {
		t.Fatalf("expected 0 doctor findings, got %d", rep.DoctorFindings)
	}
	for name, ok := range rep.HarnessEntrypoints {
		if !ok {
			t.Errorf("missing harness entrypoint: %s", name)
		}
	}
	for lang, ok := range rep.Verifiers {
		if !ok {
			t.Errorf("missing verifier: %s", lang)
		}
	}
	if !rep.Healthy {
		t.Fatalf("expected live repo report to be Healthy=true: %+v", rep)
	}

	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("json marshal failed: %v", err)
	}
	var decoded OnboardReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json unmarshal failed: %v", err)
	}
	if decoded.KernelGoFiles != rep.KernelGoFiles || !decoded.Healthy {
		t.Fatalf("json round-trip mismatch: %+v", decoded)
	}
}

func TestCheckZeroExternalDepsDetectsRequire(t *testing.T) {
	tmp := t.TempDir()
	cleanMod := filepath.Join(tmp, "clean.mod")
	if err := os.WriteFile(cleanMod, []byte("module example.com/xyz\n\ngo 1.23\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err := CheckZeroExternalDeps(cleanMod)
	if err != nil || !ok {
		t.Fatalf("expected clean go.mod to pass, got ok=%v err=%v", ok, err)
	}

	dirtyMod := filepath.Join(tmp, "dirty.mod")
	if err := os.WriteFile(dirtyMod, []byte("module example.com/xyz\n\ngo 1.23\n\nrequire github.com/foo/bar v1.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err = CheckZeroExternalDeps(dirtyMod)
	if err != nil || ok {
		t.Fatalf("expected dirty go.mod to be rejected, got ok=%v err=%v", ok, err)
	}
}

func TestCheckZeroExternalDepsRejectsTabAndBlockRequire(t *testing.T) {
	tmp := t.TempDir()
	cases := map[string]string{
		"tab":        "module example.com/xyz\n\ngo 1.23\n\nrequire\tgithub.com/foo/bar v1.0.0\n",
		"tab-block":  "module example.com/xyz\n\nrequire\t(\n\tgithub.com/foo/bar v1.0.0\n)\n",
		"nospace":    "module example.com/xyz\n\nrequire(\n\tgithub.com/foo/bar v1.0.0\n)\n",
		"multispace": "module example.com/xyz\n\nrequire   github.com/foo/bar v1.0.0\n",
		"indented":   "module example.com/xyz\n\n\t require\tgithub.com/foo/bar v1.0.0\n",
	}
	for name, body := range cases {
		path := filepath.Join(tmp, name+".mod")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if ok, err := CheckZeroExternalDeps(path); err != nil || ok {
			t.Errorf("%s: expected require to be rejected, got ok=%v err=%v", name, ok, err)
		}
	}
	// A module path or comment that merely contains the word must not false-positive.
	clean := filepath.Join(tmp, "clean2.mod")
	if err := os.WriteFile(clean, []byte("module example.com/requirements\n\ngo 1.23\n// require x v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := CheckZeroExternalDeps(clean); err != nil || !ok {
		t.Errorf("clean go.mod falsely rejected: ok=%v err=%v", ok, err)
	}
}
