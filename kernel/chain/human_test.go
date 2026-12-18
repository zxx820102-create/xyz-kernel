package chain

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const linkHeader = "上条 key\t下条 key\n"

func humanRow(key, from, to string) string {
	return segRow("S", key, from, to, "x", "1")
}

func humanReport(t *testing.T, raw, links string) HumanReport {
	t.Helper()
	r, err := load(t, []byte(raw)).HumanReach([]byte(links))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestChainHumanExample(t *testing.T) {
	raw, links := fixture(t, "human.tsv"), fixture(t, "human-links.tsv")
	r := humanReport(t, string(raw), string(links))
	c, l := r.Canonical, r.LegacyLinks
	if r.Algorithm != Algorithm || r.SrcSHA != digest(raw) || l.LinksSHA != digest(links) || c.Mode != "B" {
		t.Fatalf("provenance: %+v", r)
	}
	if c.HumanCounts != (HumanCounts{3, 2, 1}) || c.AllIncluded != (HumanCounts{4, 3, 1}) ||
		l.HumanSteps != 3 || l.ReachedZ0 != 1 || !slices.Equal(c.Unreachable, []Key{{"S", "h3"}}) {
		t.Fatalf("different cohorts or reach: %+v", r)
	}
	want := []HumanBreak{{Key{"S", "h3"}, 1, false, false}, {Key{"S", "mid"}, 1, true, true}}
	if !slices.Equal(c.Breaks, want[:1]) || !slices.Equal(l.Breaks, want) {
		t.Fatalf("breaks: %+v", r)
	}
	// Filling a legacy link must not move any canonical reading.
	patched := humanReport(t, string(raw), string(links)+"Z0-1\tmid\t合成\n")
	if !bytes.Equal(marshal(t, c), marshal(t, patched.Canonical)) ||
		patched.LegacyLinks.ReachedZ0 != 2 || patched.LegacyLinks.LinksSHA == l.LinksSHA {
		t.Fatalf("LINKS leaked into B: %+v", patched)
	}
}

func TestChainHumanRawToAndExactAcceptance(t *testing.T) {
	words := strings.Split("人类 智人 人体 大脑 情绪 心理 意识 记忆 爱 眼泪 安慰", " ")
	raw := base() + humanRow("miss", "人类", "人") +
		strings.Replace(humanRow("no", "b", "人体"), "\t收\t", "\t不收\t", 1)
	for i, word := range words {
		raw += humanRow(fmt.Sprint(i), "b", "同名（原句："+word+"）")
	}
	// A bare key belongs to the last exact 收, even across segments.
	raw += humanRow("same", "b", "智人") + single("same", "b", "旁支")
	r := humanReport(t, raw, linkHeader)
	if r.Canonical.HumanCounts != (HumanCounts{11, 11, 0}) ||
		r.Canonical.AllIncluded != (HumanCounts{12, 12, 0}) || len(r.LegacyLinks.Breaks) != 11 {
		t.Fatalf("HUM must run before normalization, one count per key: %+v", r)
	}
}

func TestChainHumanTerminalAndPending(t *testing.T) {
	// A short pending path and a longer regular path reach the same terminal.
	// The human row's own start is unreachable, as is the prefix-only bridge in LINKS.
	bridge := strings.Replace(humanRow("bridge", "b", "q"), "\t收\t", "\t收录\t", 1)
	raw := base() + strings.Replace(humanRow("fast", "a", "x"), "撑", "", 1) +
		bridge + humanRow("slow", "q", "x") + humanRow("h", "孤", "ｘ（原句：记忆）")
	r := humanReport(t, raw, linkHeader+"bridge\th\n")
	if r.Canonical.HumanCounts != (HumanCounts{1, 1, 0}) || len(r.Canonical.Breaks) != 0 ||
		!slices.Equal(r.LegacyLinks.Breaks, []HumanBreak{{Key{"S", "h"}, 1, true, false}}) {
		t.Fatalf("expected terminal accessible without pending: %+v", r)
	}
}

func TestChainHumanHeadsBranchesAndCycles(t *testing.T) {
	// The diamond reaches one shared head twice. A second head feeds
	// only h1. The closed cycle contains a human step but has no head.
	raw := base() + humanRow("top", "gap", "m") + humanRow("l", "m", "l") +
		humanRow("r", "m", "r") + humanRow("jl", "l", "j") + humanRow("jr", "r", "j") +
		humanRow("join", "j", "k") + humanRow("other", "孤", "k") +
		humanRow("h1", "k", "情绪") + humanRow("h2", "j", "心理") +
		humanRow("u", "v", "眼泪") + humanRow("v", "眼泪", "v")
	links := linkHeader + "top\tl\ntop\tr\nl\th1\nr\th1\nr\th1\nother\th1\nl\th2\nu\tv\nv\tu\nmissing\ttop\n"
	got := humanReport(t, raw, links)
	want := []HumanBreak{{Key{"S", "top"}, 2, false, false}, {Key{"S", "other"}, 1, false, false}}
	if !slices.Equal(got.Canonical.Breaks, want) || !slices.Equal(got.LegacyLinks.Breaks, want) ||
		len(got.Canonical.Unreachable) != 3 || got.LegacyLinks.ReachedZ0 != 0 {
		t.Fatalf("head visits: %+v", got)
	}
	// A single valid branch to any Z0 counts, even alongside a dead end.
	more := humanReport(t, raw+single("z", "far", "爱"), links+"z\th1\n")
	if more.LegacyLinks.ReachedZ0 != 2 || !slices.Equal(more.LegacyLinks.Breaks,
		[]HumanBreak{{Key{"S", "top"}, 1, false, false}}) {
		t.Fatalf("Z0 start and mixed branches: %+v", more)
	}
}

func TestChainHumanLinksInput(t *testing.T) {
	table := load(t, []byte(base()+humanRow("h", "b", "记忆")))
	for _, links := range []string{
		"", "错表\n", "上条 key\n", "下条 key\n", "上条 key\t上条 key\t下条 key\n",
		"上条 key\t下条 key\t下条 key\n", linkHeader + "x\ny\n", linkHeader + "x\ty\tz\n",
		linkHeader + "x\t\n", linkHeader + "\xff\ty\n", linkHeader + "\"x\ty\n",
	} {
		if _, err := table.HumanReach([]byte(links)); err == nil {
			t.Errorf("accepted malformed LINKS %q", links)
		}
	}
	r, err := table.HumanReach([]byte("说明\t下条 key\t上条 key\n\"a\tb\"\th\tZ0-1\n"))
	if err != nil || r.LegacyLinks.ReachedZ0 != 1 {
		t.Fatalf("named columns: %+v, %v", r, err)
	}
	empty := humanReport(t, base(), linkHeader)
	if empty.Canonical.HumanSteps != 0 || empty.LegacyLinks.HumanSteps != 0 || bytes.Contains(marshal(t, empty), []byte("null")) {
		t.Fatalf("empty report: %+v", empty)
	}
}
