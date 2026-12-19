package chain

import (
	"strings"
	"testing"
)

func TestChainQueries(t *testing.T) {
	g := load(t, fixture(t, "small.tsv"))
	gaps, err := g.Gaps("B")
	if err != nil || len(gaps.Unreachable) != 6 || gaps.Root.Label != "根" {
		t.Fatal(gaps, err)
	}
	if _, err := g.Gaps(""); err == nil {
		t.Fatal("implicit mode")
	}
	if _, err := g.Path("A", "不存在"); err == nil {
		t.Fatal("unknown node")
	}
	if p, err := g.Path("A", "丁"); err != nil || p.Status != "不可达" {
		t.Fatal(p, err)
	}
	if p, err := g.Path("B", "根"); err != nil || p.Status != "无步骤" || len(p.Weakest) != 0 {
		t.Fatal(p, err)
	}
	for _, target := range []string{"丁", digest([]byte("丁")), digest([]byte("丁"))[:12], "S/04"} {
		p, err := g.Path("B", target)
		if err != nil || len(p.Steps) != 4 || !p.ViaPending || p.Steps[2].Key.Key != "03" || p.Weakest[0].Number != 3 || p.Steps[3].Relation != "先后" {
			t.Fatal(p, err)
		}
	}
	p, err := g.Path("A", "乙")
	if err != nil || len(p.Weakest) != 2 || relation(Key{}, "未标") != "未知" {
		t.Fatal(p, err)
	}
}

func TestChainRelTable(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(relTable, "\n"), "\n")
	if len(lines) < 2 || lines[0] != "seg\tkey\t关系\t依据" {
		t.Fatalf("bad rel.tsv header: %q", lines[0])
	}
	seen := map[Key]bool{}
	for i, line := range lines[1:] {
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			t.Fatalf("rel.tsv line %d: want 4 cols, got %d", i+2, len(cols))
		}
		k := Key{cols[0], cols[1]}
		if seen[k] {
			t.Fatalf("rel.tsv line %d: duplicate key %v", i+2, k)
		}
		seen[k] = true
		if cols[2] != "未知" && !allowedRelations[cols[2]] {
			t.Fatalf("rel.tsv line %d: disallowed relation %q", i+2, cols[2])
		}
		if trim(cols[3]) == "" {
			t.Fatalf("rel.tsv line %d: empty evidence", i+2)
		}
	}
	if got := relation(Key{"Z0", "F2a"}, "任意"); got != "物理因果" {
		t.Fatalf("want 物理因果, got %q", got)
	}
	if got := relation(Key{"Z0", "Z0-1"}, "任意"); got != "未知" {
		t.Fatalf("want 未知, got %q", got)
	}
	if got := relation(Key{"Z0", "Z0-2"}, "先后"); got != "未知" {
		t.Fatalf("explicit 未知 in rel.tsv must override how.tsv, got %q", got)
	}
	if got := relation(Key{"S", "04"}, "先后"); got != "先后" {
		t.Fatalf("want fallback 先后, got %q", got)
	}
}

func TestChainAnalogyExcludedFromA(t *testing.T) {
	k := Key{"Z0", "A1"}
	orig, had := relByKey[k]
	relByKey[k] = relationAnalogy
	t.Cleanup(func() {
		if had {
			relByKey[k] = orig
		} else {
			delete(relByKey, k)
		}
	})
	raw := []byte(base() + single("A1", "a", "类比点"))
	g := load(t, raw)
	pb, err := g.Path("B", "类比点")
	if err != nil || pb.Status != "可达" || len(pb.Steps) != 1 || pb.Steps[0].Relation != relationAnalogy {
		t.Fatalf("mode B path: %+v %v", pb, err)
	}
	pa, err := g.Path("A", "类比点")
	if err != nil || pa.Status != "不可达" {
		t.Fatalf("mode A should exclude analogy edge: %+v %v", pa, err)
	}
	rep := g.Reach()
	if rep.B.Num != 2 || rep.B.Den != 2 {
		t.Fatalf("mode B reach should still count analogy edge: %+v", rep.B.Count)
	}
	if rep.A.Num != 1 || rep.A.Den != 1 {
		t.Fatalf("mode A reach should exclude analogy edge: %+v", rep.A.Count)
	}
}

func TestChainAmbiguity(t *testing.T) {
	prefix := digest([]byte("a"))[:4]
	g := load(t, []byte(base()+single("3", "b", prefix)))
	if _, err := g.Path("B", prefix); err == nil || !strings.Contains(err.Error(), "歧义") {
		t.Fatal(err)
	}
	g = load(t, fixture(t, "small.tsv"))
	seen := map[string]bool{}
	for _, label := range g.labels {
		prefix := digest([]byte(label))[:1]
		if seen[prefix] {
			if _, err := g.Path("B", prefix); err == nil || !strings.Contains(err.Error(), "歧义") {
				t.Fatal(err)
			}
			return
		}
		seen[prefix] = true
	}
	t.Fatal("missing collision control")
}

func TestChainHowVersion(t *testing.T) {
	if Algorithm != "chain-v1" || digest([]byte(howTable)) != "62485ec5cb5942ccf021f414011feee2bc6cfb0734a5705a47136713e3ff60f4" {
		t.Fatal("review how.tsv with its algorithm version")
	}
}
