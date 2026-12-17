package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func TestChainCLI(t *testing.T) {
	src := filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv")
	prev := filepath.Join(t.TempDir(), "prev.json")
	run := func(args ...string) []byte {
		t.Helper()
		var b bytes.Buffer
		if err := runChain(args, &b); err != nil || !json.Valid(b.Bytes()) {
			t.Fatalf("%v: %v", args, err)
		}
		return b.Bytes()
	}
	if err := os.WriteFile(prev, run("reach", src, "--manifest"), 0600); err != nil {
		t.Fatal(err)
	}
	run("check", "--prev", prev, src)
	run("reach", src)
	run("path", "--mode", "B", src, "丁")
	run("gaps", src, "--mode", "A")
	for _, args := range [][]string{{"path", src, "丁"}, {"gaps", src}, {"check", src, "--prev", ""}, {"check", "--prev", prev, src, "--prev", prev}, {"reach", src, "--prev", prev}, {"check", src}} {
		var b bytes.Buffer
		if err := runChain(args, &b); err == nil || b.Len() != 0 {
			t.Fatalf("did not fail closed: %v", args)
		}
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"撤回", "更正"} {
		lines := strings.Split(string(raw), "\n")
		if kind == "撤回" {
			lines = append(lines[:3], lines[4:]...)
		} else {
			lines[3] = strings.Replace(lines[3], "候选", "假说", 1)
		}
		path := filepath.Join(t.TempDir(), "candidate.tsv")
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600); err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		err := runChain([]string{"check", path, "--prev", prev}, &b)
		if err == nil || !strings.Contains(err.Error(), kind) || b.Len() != 0 {
			t.Fatalf("%s: %v", kind, err)
		}
	}
}

func TestChainPriorityCLI(t *testing.T) {
	src := filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv")
	for _, args := range [][]string{
		{"cuts", src}, {"frontier", src}, {"cuts", src, "--mode", "B", "--top", "1"},
		{"frontier", src, "--mode", "A", "--min", "2"}, {"cuts", src, "--mode", "B", "--strict-time"},
		{"cuts", src, "--mode", "B", "--min", "-1"}, {"frontier", src, "--mode", "B", "--top", "0"},
		{"frontier", src, "--mode", "B", "--top", "bad"}, {"cuts", src, "--mode", "B", "--min", "2", "--min", "1"},
		{"cuts", src, "--mode", "A", "--manifest"}, {"gaps", src, "--mode", "A", "--top", "1"},
	} {
		var b bytes.Buffer
		if err := runChain(args, &b); err == nil || b.Len() > 0 {
			t.Fatalf("accepted %v", args)
		}
	}
	var b bytes.Buffer
	if err := runChain([]string{"cuts", src, "--mode", "B", "--min", "2"}, &b); err != nil {
		t.Fatal(err)
	}
	var report chain.CutReport
	if err := json.Unmarshal(b.Bytes(), &report); err != nil || len(report.Cuts) == 0 || report.Cuts[len(report.Cuts)-1].LostSteps < 2 {
		t.Fatal(err, report)
	}
	o, err := parseChain([]string{"frontier", src, "--mode", "A", "--top", "1", "--strict-time"})
	if err != nil || o.top != 1 || !o.strict {
		t.Fatal(o, err)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	table, err := chain.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	f, err := table.Frontier(o.mode, o.top)
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	var last string
	for i := 0; i < 2; i++ {
		b.Reset()
		if err := writeFrontier(json.NewEncoder(&b), f, o.strict, base); err != nil {
			t.Fatal(err)
		}
		var out frontierReport
		if err := json.Unmarshal(b.Bytes(), &out); err != nil || len(out.Heads) != 1 || out.Total != 3 || !out.StrictTime {
			t.Fatal(err, out)
		}
		h := out.Heads[0]
		got, err := os.ReadFile(h.Pool)
		want, n := f.Pool(h.Head, true)
		if err != nil || n == 0 || h.PoolN != n || !bytes.Equal(got, want) || h.Pool == last {
			t.Fatal(err, h)
		}
		last = h.Pool
	}
	b.Reset()
	if err := writeFrontier(json.NewEncoder(&b), f, false, src); err == nil || b.Len() != 0 {
		t.Fatal("invalid output directory")
	}
	after, err := os.ReadFile(src)
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatal("input changed")
	}
}

func TestChainCLITasksAndSpectrum(t *testing.T) {
	src := filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv")
	for _, args := range [][]string{{"gaps", src, "--mode", "B", "--tasks", "1"}, {"spectrum", src, "--mode", "A"}, {"spectrum", src, "--mode", "B"}} {
		var b bytes.Buffer
		if err := runChain(args, &b); err != nil || !json.Valid(b.Bytes()) {
			t.Fatalf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"gaps", src, "--mode", "B", "--tasks"}, {"gaps", src, "--mode", "B", "--tasks", "0"}, {"gaps", src, "--mode", "B", "--tasks", "x"},
		{"gaps", src, "--mode", "B", "--tasks", "1", "--tasks", "2"}, {"path", src, "丁", "--mode", "B", "--tasks", "1"},
		{"reach", src, "--tasks", "1"}, {"spectrum", src}, {"spectrum", src, "--mode", "B", "--manifest"},
	} {
		var b bytes.Buffer
		if err := runChain(args, &b); err == nil || b.Len() != 0 {
			t.Fatalf("did not fail closed: %v", args)
		}
	}
}
