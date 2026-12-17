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

func chainRow(seg, key, from, to, verdict string) string {
	// seg key from to what how mya scale page revid grade 机械核 非作者判 判词理由 收否 原句
	return strings.Join([]string{seg, key, from, to, "传递", "先后", "2", "合成", "页", "1", "原句直说", "核", verdict, "合成", "收", "原句"}, "\t")
}

func runDAG(t *testing.T, src string) chainDAGReport {
	t.Helper()
	var b bytes.Buffer
	if err := runChain([]string{"dag", src}, &b); err != nil {
		t.Fatalf("chain dag: %v", err)
	}
	var rep chainDAGReport
	if err := json.Unmarshal(b.Bytes(), &rep); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b.String())
	}
	return rep
}

// chain dag goes from the xyz-hyper entry to CosmicCommonsDAG.AddNode / VerifyNode.
func TestChainDAGCleanChain(t *testing.T) {
	rows := []string{chain.Header,
		chainRow("Z0", "Z0-1", "根", "甲", "撑"),
		chainRow("Z0", "Z0-2", "甲", "乙", "撑"),
		chainRow("S", "03", "乙", "丙", ""), // no non-author verdict yet
		chainRow("S", "04", "乙", "丁", "半撑"),
	}
	src := filepath.Join(t.TempDir(), "clean.tsv")
	if err := os.WriteFile(src, []byte(strings.Join(rows, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rep := runDAG(t, src)
	if rep.DAG != "ok" || rep.Rows != 4 || rep.Placed != 4 || rep.Breaks != 0 || rep.Blocked != 0 || rep.VerdictFilled != 3 || rep.PlacedVerified != 3 || rep.Unverified != 1 {
		t.Fatalf("clean chain: %+v", rep)
	}
}

func TestChainDAGBreakAndCycle(t *testing.T) {
	rows := []string{chain.Header,
		chainRow("Z0", "Z0-1", "根", "甲", "撑"),
		chainRow("S", "02", "断头", "孤枝", "撑"), // nothing ends at 断头: parent missing -> break
		chainRow("S", "03", "孤枝", "末", "撑"),  // downstream of the break: unreached
		chainRow("S", "04", "环一", "环二", "撑"), // cycle: neither can be placed (unreached, not a break)
		chainRow("S", "05", "环二", "环一", "撑"),
	}
	src := filepath.Join(t.TempDir(), "broken.tsv")
	if err := os.WriteFile(src, []byte(strings.Join(rows, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rep := runDAG(t, src)
	if rep.DAG != "broken" || rep.Rows != 5 || rep.Placed != 1 || rep.Breaks != 1 || rep.Blocked != 3 || rep.VerdictFilled != 5 || rep.PlacedVerified != 1 || rep.Unverified != 0 {
		t.Fatalf("broken chain: %+v", rep)
	}
	if len(rep.BreakKeys) != 1 || rep.BreakKeys[0] != "S/02" {
		t.Fatalf("break keys: %v", rep.BreakKeys)
	}
}

// Unverified is the count of blank 非作者判 cells over ALL included rows: rows stuck behind a
// break or a cycle must be counted by their own cell, not as "unverified" just for being unplaced.
func TestChainDAGUnverifiedIgnoresPlacement(t *testing.T) {
	rows := []string{chain.Header,
		chainRow("Z0", "Z0-1", "根", "甲", "撑"),
		chainRow("S", "02", "断头", "孤枝", "撑"),  // break, verdict filled
		chainRow("S", "03", "孤枝", "末", "撑"),   // blocked behind the break, verdict filled
		chainRow("S", "04", "环一", "环二", ""),   // cycle, blank
		chainRow("S", "05", "环二", "环一", "半撑"), // cycle, filled
		chainRow("S", "06", "甲", "乙", ""),     // placed, blank
	}
	src := filepath.Join(t.TempDir(), "mixed.tsv")
	if err := os.WriteFile(src, []byte(strings.Join(rows, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rep := runDAG(t, src)
	if rep.Rows != 6 || rep.Unverified != 2 || rep.VerdictFilled != 4 || rep.PlacedVerified != 1 || rep.Placed != 2 || rep.Breaks != 1 || rep.Blocked != 3 {
		t.Fatalf("mixed chain: %+v", rep)
	}
	if rep.Semantics == "" {
		t.Fatalf("semantics note missing: %+v", rep)
	}
}

func TestChainDAGSyntheticSample(t *testing.T) {
	src := filepath.Join("..", "..", "kernel", "chain", "testdata", "small.tsv")
	rep := runDAG(t, src)
	// The synthetic sample is built with two broken heads (S/11, S/21), loops and pending rows.
	if rep.DAG != "broken" || rep.Rows != 28 || rep.Breaks < 2 || rep.Placed+rep.Breaks+rep.Rejected+rep.Blocked != rep.Rows {
		t.Fatalf("small sample: %+v", rep)
	}
	if rep.VerdictFilled+rep.Unverified != rep.Rows {
		t.Fatalf("verified/unverified do not add up: %+v", rep)
	}
	for _, args := range [][]string{{"dag", src, "--mode", "A"}, {"dag", src, "--manifest"}, {"dag"}} {
		var b bytes.Buffer
		if err := runChain(args, &b); err == nil || b.Len() != 0 {
			t.Fatalf("did not fail closed: %v", args)
		}
	}
}
