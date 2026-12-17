package chain

import (
	"slices"
	"strings"
	"testing"
)

func TestChainCutDetails(t *testing.T) {
	table := load(t, fixture(t, "small.tsv"))
	if _, err := table.Cuts("", 1); err == nil {
		t.Fatal("missing mode")
	}
	if _, err := table.Cuts("B", -1); err == nil {
		t.Fatal("negative minimum")
	}
	for _, mode := range []string{"A", "B"} {
		report, err := table.Cuts(mode, 0)
		if err != nil {
			t.Fatal(err)
		}
		g := table.graph(mode == "A")
		// Remove one edge and walk from scratch, independent of the BFS subtree.
		want := map[Key][]string{}
		for i, r := range table.rows {
			if !r.included || (mode == "A" && r.pending) {
				continue
			}
			copyTable := *table
			copyTable.rows = slices.Clone(table.rows)
			copyTable.rows[i].included = false
			after := copyTable.graph(mode == "A")
			for v, hit := range g.reached {
				if hit && !after.reached[v] {
					want[r.id] = append(want[r.id], table.labels[v])
				}
			}
		}
		if len(want) != len(report.Cuts) || report.Cuts[0].Key != root {
			t.Fatal(mode, len(want), len(report.Cuts))
		}
		for i, c := range report.Cuts {
			names := want[c.Key]
			slices.Sort(names)
			if len(names) == 0 || !slices.Equal(names, c.LostNodes) || !slices.Contains(names, c.Target) {
				t.Fatalf("%s %v %v", mode, c, names)
			}
			delete(want, c.Key)
			steps := 1
			for v, label := range table.labels {
				if slices.Contains(names, label) {
					steps += len(g.out[v])
				}
			}
			if c.LostSteps != steps || (i > 0 && report.Cuts[i-1].LostSteps < steps) {
				t.Fatal(c)
			}
		}
		filtered, err := table.Cuts(mode, report.Cuts[0].LostSteps)
		if err != nil || len(filtered.Cuts) != 1 {
			t.Fatal(filtered, err)
		}
	}
}

func TestChainFrontier(t *testing.T) {
	table := load(t, fixture(t, "small.tsv"))
	if _, err := table.Frontier("X", 1); err == nil {
		t.Fatal("invalid mode")
	}
	if _, err := table.Frontier("A", -1); err == nil {
		t.Fatal("negative limit")
	}
	for mode, total := range map[string]int{"A": 3, "B": 1} {
		f, err := table.Frontier(mode, 0)
		if err != nil || f.Total != total || len(f.Heads) != total {
			t.Fatal(mode, f.Heads, err)
		}
		h := f.Heads[0]
		if h.Target != "断头" || h.GainSteps != 4 || h.Key != (Key{"S", "11"}) || h.Mya == nil || *h.Mya != 2 {
			t.Fatal(h)
		}
		if mode == "A" && (f.Heads[1].Target != "丙" || f.Heads[2].Target != "戊") {
			t.Fatal(f.Heads)
		}
	}
	// Two heads share a cycle. Count both parallel steps, but skip the
	// already reachable subgraph even when an edge points back to the root.
	raw := base() + single("h", "h", "x") + single("k", "k", "x") + single("p", "x", "y") + single("q", "x", "y") + single("r", "y", "x") + single("s", "y", "a")
	f, err := load(t, []byte(raw)).Frontier("B", 1)
	if err != nil || f.Total != 2 || len(f.Heads) != 1 || f.Heads[0].Target != "h" || f.Heads[0].GainSteps != 5 {
		t.Fatal(f.Heads, err)
	}
}

func TestChainStartPools(t *testing.T) {
	step := func(key, u, v, age string) string {
		return strings.Replace(single(key, u, v), "\t1\t", "\t"+age+"\t", 1)
	}
	raw := base() + step("2", "a", "new", "97") + step("3", "a", "approx", "98") + step("4", "a", "old", "101") + step("5", "a", "undated", "NaN") + step("6", "h", "x", "?") + step("7", "h", "z", "100") + step("8", "k", "x", "") + step("9", "a", "old2", "101") + step("zz", "a", "b", "101")
	f, err := load(t, []byte(raw)).Frontier("B", 0)
	if err != nil || len(f.Heads) != 2 {
		t.Fatal(err)
	}
	if f.Heads[0].Mya == nil || *f.Heads[0].Mya != 100 || f.Heads[1].Mya != nil {
		t.Fatal(f.Heads)
	}
	strict := "101.0\tZ0\told\n101.0\tZ0\told2\n101.0\tZ0\tb\n"
	for _, tc := range []struct {
		i      int
		strict bool
		want   string
	}{
		{0, true, strict}, {1, true, ""},
		{0, false, strict + "98.0\tZ0\tapprox\nNone\tZ0\tundated\n"},
		{1, false, strict + "98.0\tZ0\tapprox\n97.0\tZ0\tnew\nNone\tZ0\tundated\n"},
	} {
		b, n := f.Pool(f.Heads[tc.i], tc.strict)
		if string(b) != tc.want || n != strings.Count(tc.want, "\n") {
			t.Fatalf("%+v got %d %q", tc, n, b)
		}
	}
	for value, want := range map[float64]string{1e-5: "1e-05", 1e-4: "0.0001", 1e16: "1e+16", 0: "0.0"} {
		if got := ageText(&value); got != want {
			t.Fatal(value, got)
		}
	}
}
