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
	if err != nil || len(p.Weakest) != 2 || relation("未标") != "未知" {
		t.Fatal(p, err)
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
