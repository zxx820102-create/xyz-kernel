package chain

import (
	"strings"
	"testing"
)

func segRow(seg, key, u, v, what, age string) string {
	return strings.Join([]string{seg, key, u, v, what, "先后", age, "", "", "", "原句直说", "", "撑", "", "收", "x"}, "\t") + "\n"
}

// A2CHAIN-3: every cut edge that loses enough other steps becomes one repair card.
func TestCutTasks(t *testing.T) {
	raw := Header + "\n" + segRow("Z0", "Z0-1", "a", "b", "x", "1") +
		segRow("Z0", "k1", "b", "c", "x", "443") + segRow("Z1", "g1", "b", "x1", "x", "400") + segRow("Z2", "g2", "b", "y1", "x", "—") +
		segRow("Z0", "k2", "c", "d", "x", "300") + segRow("Z0", "k3", "d", "e", "x", "200")
	tab := load(t, []byte(raw))
	list, err := tab.CutTasks("B", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 2 || list.Tasks[0].Key.Key != "Z0-1" || list.Tasks[1].Key.Key != "k1" {
		t.Fatalf("tasks %+v", list.Tasks)
	}
	top := list.Tasks[0]
	if top.From != "a" || top.To != "b" || top.LostNodes != 6 || top.LostOtherSteps != 5 || top.Grade != "原句直说" {
		t.Fatalf("top card %+v", top)
	}
	if len(top.NextSteps) != 3 || top.NextSteps[0].Mya != "443" || top.NextSteps[2].Mya != "—" || top.NextSteps[1].To != "x1" {
		t.Fatalf("next steps %+v", top.NextSteps)
	}
	if top.ToSegs != 3 || !top.GenericTo || list.Tasks[1].GenericTo || list.UpstreamNeeded != 3 {
		t.Fatalf("generic flag %+v", list)
	}
	// The same numbers Reach reports for the cut: tasks and Reach never disagree.
	for _, c := range tab.Reach().B.Cuts {
		if c.Key.Key == "Z0-1" && (c.LostNodes != top.LostNodes || c.LostOtherSteps != top.LostOtherSteps) {
			t.Fatalf("reach says %+v", c)
		}
	}
	if big, _ := tab.CutTasks("B", 99); big.Tasks == nil || len(big.Tasks) != 0 {
		t.Fatal("empty list must be [] not null")
	}
	if _, err := tab.CutTasks("", 2); err == nil {
		t.Fatal("mode must be explicit")
	}
}

func TestSpectrumCategory(t *testing.T) {
	for what, want := range map[string]string{
		"能量(极高温、高密度)": "能量", "结构：球状恒星分布；物质：恒星与气体": "结构", "物质": "物质", "信息(基因)": "信息",
		"结构+信息(分子序列可被复制)": "混合", "能量与结构(膜)": "混合", "物质→能量": "转化", "能量→物质(粒子)": "转化",
		"C100 补桥（12-11）": "批次标签", "断口补桥(12-10)": "批次标签", "物质补桥": "批次标签",
		"遗传物质(DNA)": "未分类", "Archaeplastida": "未分类", "": "未分类", "能量→遗传物质": "未分类",
	} {
		if got := SpectrumCategory(what); got != want {
			t.Errorf("%q: got %s want %s", what, got, want)
		}
	}
}

func TestSpectrumAddsUp(t *testing.T) {
	raw := Header + "\n" + segRow("Z0", "Z0-1", "a", "b", "能量(光)", "1") + segRow("Z0", "k1", "b", "c", "结构+信息", "1") +
		segRow("Z1", "k2", "c", "d", "断口补桥（12-10）", "1") + segRow("Z1", "k3", "d", "e", "无关文字", "1") + segRow("Z1", "k4", "e", "f", "物质→能量", "1")
	s, err := load(t, []byte(raw)).Spectrum("B")
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, c := range s.Categories {
		sum += c.Num
	}
	if s.Total.Den != 5 || sum != 5 || s.Categories["能量"].Num != 1 || s.Categories["混合"].Num != 1 || s.Categories["批次标签"].Num != 1 ||
		s.Categories["未分类"].Num != 1 || s.Categories["转化"].Num != 1 || s.Covered.Num != 2 || s.Unclassified["Z1"] != 1 ||
		len(s.BatchLabels) != 1 || s.BatchLabels[0].Key.Key != "k2" {
		t.Fatalf("%+v", s)
	}
	if _, err := load(t, []byte(raw)).Spectrum("C"); err == nil {
		t.Fatal("mode must be A or B")
	}
}
