package main

import (
	"os"
	"strings"
	"testing"
)

func TestAuditNestedAndMissing(t *testing.T) {
	root := ttMiniRepo(t)
	if len(runCodeSelfDoctor(t.TempDir())) == 0 || len(runCodeSelfDoctor(root+"/kernel/k.go")) == 0 {
		t.Fatal("empty or invalid source root")
	}
	if !BuildOnboardReport(root).Healthy {
		t.Fatal("clean")
	}
	ttWrite(t, root, "kernel/nested/n.go", "package nested\nfunc F(){"+strings.Repeat("if true{};", 17)+"}")
	if ttGate(t, root).Passed() || BuildOnboardReport(root).Healthy {
		t.Fatal("nested high complexity omitted")
	}
	ttWrite(t, root, "kernel/nested/n.go", "package nested")
	ttWrite(t, root, "cmd/xyz-hyper/sub/n.go", "not Go")
	if ttGate(t, root).Passed() || BuildOnboardReport(root).Healthy {
		t.Fatal("parse failure omitted")
	}
	ttWrite(t, root, "cmd/xyz-hyper/sub/n.go", "package sub")
	if err := os.Remove(root + "/verifiers/web/xyz-browser-verifier.html"); err != nil {
		t.Fatal(err)
	}
	if BuildOnboardReport(root).Healthy {
		t.Fatal("verifier missing")
	}
	if len(runCodeSelfDoctor(root+"/missing")) == 0 {
		t.Fatal("unreadable directory appeared clean")
	}
}
func TestHotspotSampleAndLines(t *testing.T) {
	if historyStatus(hotspotReport{}) != "insufficient_history" {
		t.Fatal("no evidence")
	}
	if historyStatus(hotspotReport{meaningfulCommits: 2}) != "insufficient_history" {
		t.Fatal("couplings require three commits")
	}
	if historyStatus(hotspotReport{meaningfulCommits: 3}) != "descriptive_only" {
		t.Fatal("descriptive")
	}
	for text, want := range map[string]int{"": 0, "x": 1, "x\n": 1, "x\ny": 2, "x\ny\n": 2} {
		if physicalLines([]byte(text)) != want {
			t.Errorf("%q", text)
		}
	}
}
