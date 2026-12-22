package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// conceptCorpus: 虚构笔记。每条都是复核时实测会被误命中的句子，或是真命中的目标句。
var conceptCorpus = []string{
	"昨晚失眠到凌晨三点，记录一下呼吸节律",
	"最近总是睡不着，试着写下担忧",
	"这件事不着急，下周再说",
	"用不着买新的显示器",
	"REST API design notes",
	"我离不开这个家",
	"那天想不开，一个人走了很久",
	"新买的电脑键盘很好用",
	"电脑坏了",
	"git commit -m fix typo",
	"我们的约定：星期六见",
	"项目周报：本周工作",
	"时间过得好快",
	"I love this song",
	"压力测试报告",
	"那晚很孤独，一个人哭了",
	"lonely night, felt sad",
	"应用闪退",
	"量子力学与超导材料实验记录",
	"双击安装包报错，已改成 Start-XYZ.command",
	"把加密卷放进同步盘前先跑一遍冲突扫描",
	"那段低谷期很焦虑，后来慢慢走出来了",
	"星期六十点北门看树的最终决定",
	"跨窗口 handoff 必须核对最新存档行数",
	"每晚写一行 gratitude 小记",
	"time.sleep(5) 后重试",
	"Promise.all 并发请求写法",
	"car crash on the highway, still shaking",
	"把猫带走了",
	"下个月搬家到杭州",
	"Mac 进入睡眠模式后唤醒失败",
	"最近感觉人生卡住了，什么都不想做",
	"I feel stuck in my life lately",
	"承诺他明年一起旅行",
	"决策树模型 decision tree 调参",
	"凌晨流量低谷时段发布新版本",
}

func conceptVault(t *testing.T, texts []string) (string, [32]byte) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	key := [32]byte{7}
	var rows []record
	for i, tx := range texts {
		rows = append(rows, makeRecord("text", zeroSHA, fmt.Sprint("concept#", i), "note", tx))
	}
	raw, err := encodeRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := seal(filepath.Join(dir, "vol-0001.xyze"), key, raw); err != nil {
		t.Fatal(err)
	}
	return dir, key
}

func conceptHits(t *testing.T, dir string, key [32]byte, q string) []string {
	t.Helper()
	res, err := searchVaultDir(dir, key, q, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range res.Matches {
		out = append(out, m.Text)
	}
	return out
}

func inList(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// 真命中要有，没有真命中时不能拿不相干的句子凑数（说真话）。
// 每条禁出现的句子只违反一种风险：二字片段、一词多义、情绪与工作混用、查询侧凑词。
func TestHumanConceptRecallTrueHitsAndNoStrays(t *testing.T) {
	dir, key := conceptVault(t, conceptCorpus)
	cases := []struct {
		name   string
		query  string
		want   []string
		forbid []string
	}{
		// 正例：每个新组至少一条
		{"sleep_3char", "睡不着", []string{"昨晚失眠到凌晨三点，记录一下呼吸节律"}, nil},
		{"sleep_en", "insomnia", []string{"最近总是睡不着，试着写下担忧", "昨晚失眠到凌晨三点，记录一下呼吸节律"}, nil},
		{"emotion", "难过", []string{"那段低谷期很焦虑，后来慢慢走出来了"}, nil},
		{"stuck_3char", "打不开", []string{"双击安装包报错，已改成 Start-XYZ.command", "应用闪退"}, nil},
		{"newpc_3char", "换电脑", []string{"把加密卷放进同步盘前先跑一遍冲突扫描"}, nil},
		{"decision", "约定", []string{"星期六十点北门看树的最终决定"}, nil},
		{"handoff", "接力", []string{"跨窗口 handoff 必须核对最新存档行数"}, nil},
		{"warmth", "感恩", []string{"每晚写一行 gratitude 小记"}, nil},
		// 反例一：多字词的二字片段不能当独立词
		{"frag_sleep", "失眠", nil, []string{"这件事不着急，下周再说", "用不着买新的显示器"}},
		{"frag_stuck_cn", "报错", nil, []string{"我离不开这个家"}},
		{"frag_stuck_en", "error", nil, []string{"我离不开这个家", "那天想不开，一个人走了很久"}},
		{"frag_sync_cn", "同步", nil, []string{"新买的电脑键盘很好用", "电脑坏了"}},
		{"frag_sync_en", "sync", nil, []string{"新买的电脑键盘很好用", "电脑坏了"}},
		// 反例二：一词多义的词不进组
		{"poly_rest", "insomnia", nil, []string{"REST API design notes"}},
		{"poly_rest_rev", "rest api", nil, []string{"昨晚失眠到凌晨三点，记录一下呼吸节律"}},
		{"poly_decision", "decision", nil, []string{"git commit -m fix typo"}},
		{"poly_commit", "commit", nil, []string{"我们的约定：星期六见"}},
		{"poly_time", "时间", nil, []string{"项目周报：本周工作"}},
		{"poly_work", "work", nil, []string{"时间过得好快"}},
		{"poly_friend", "friend", nil, []string{"I love this song"}},
		{"poly_sleep", "insomnia", nil, []string{"time.sleep(5) 后重试"}},
		{"poly_promise", "决定", nil, []string{"Promise.all 并发请求写法"}},
		{"poly_crash_cn", "报错", nil, []string{"car crash on the highway, still shaking"}},
		{"poly_crash_en", "error", nil, []string{"car crash on the highway, still shaking"}},
		{"poly_move", "同步", nil, []string{"把猫带走了", "下个月搬家到杭州"}},
		{"poly_move_rev", "搬家", nil, []string{"把猫带走了"}},
		// 「睡眠」是电脑睡眠模式与日常睡眠两义词：不进失眠组（r3）
		{"poly_sleepmode", "睡眠模式", nil, []string{"昨晚失眠到凌晨三点，记录一下呼吸节律", "最近总是睡不着，试着写下担忧"}},
		{"poly_sleepmode_rev", "失眠", nil, []string{"Mac 进入睡眠模式后唤醒失败"}},
		// 「卡住/stuck」是程序卡住与人生卡住两义词：搜报错不能带出私人低落日记，搜心情也不能带出报错记录（r4）
		{"poly_stuck_cn", "报错", nil, []string{"最近感觉人生卡住了，什么都不想做", "I feel stuck in my life lately"}},
		{"poly_stuck_en", "error", nil, []string{"最近感觉人生卡住了，什么都不想做", "I feel stuck in my life lately"}},
		{"poly_stuck_cn_rev", "人生卡住了", nil, []string{"应用闪退", "双击安装包报错，已改成 Start-XYZ.command"}},
		{"poly_stuck_en_rev", "stuck in my life", nil, []string{"应用闪退", "双击安装包报错，已改成 Start-XYZ.command"}},
		// 「决策/decision」会经决策树（decision tree）带出私人的承诺，反过来也不行（r4）
		{"poly_decisiontree_cn", "决策树", nil, []string{"承诺他明年一起旅行"}},
		{"poly_decisiontree_en", "decision tree", nil, []string{"承诺他明年一起旅行"}},
		{"poly_decisiontree_rev", "承诺", nil, []string{"决策树模型 decision tree 调参"}},
		// 「低谷」是流量低谷、低谷电价与人生低谷两义词：不进情绪组（同 r4 的标准）
		{"poly_trough", "流量低谷", nil, []string{"那晚很孤独，一个人哭了", "lonely night, felt sad"}},
		{"poly_trough_rev", "难过", nil, []string{"凌晨流量低谷时段发布新版本"}},
		// 反例三：工作里的「压力测试」不能带出私人情绪日记，反过来也不行
		{"stress_cn", "压力测试", nil, []string{"那晚很孤独，一个人哭了", "lonely night, felt sad"}},
		{"stress_en", "stress test", nil, []string{"那晚很孤独，一个人哭了", "lonely night, felt sad"}},
		{"sad_vs_stress", "难过", nil, []string{"压力测试报告"}},
		// 反例四：查询侧两个词各出一个二字片段，不能凑成「打不开」
		{"query_side_join", "打不过 不开心", nil, []string{"应用闪退"}},
	}
	for _, tc := range cases {
		got := conceptHits(t, dir, key, tc.query)
		for _, w := range tc.want {
			if !inList(got, w) {
				t.Errorf("%s: 查询 %q 应当找到 %q，实际 %q", tc.name, tc.query, w, got)
			}
		}
		for _, f := range tc.forbid {
			if inList(got, f) {
				t.Errorf("%s: 查询 %q 不该带出 %q，实际 %q", tc.name, tc.query, f, got)
			}
		}
	}
}

// 没有任何真命中时说「没有匹配」，别给一条不相干的。
func TestHumanConceptRecallEmptyIsEmpty(t *testing.T) {
	dir, key := conceptVault(t, conceptCorpus)
	for _, q := range []string{"报错", "error", "同步", "量子糖果"} {
		got := conceptHits(t, dir, key, q)
		for _, g := range got {
			if strings.Contains(g, "离不开") || strings.Contains(g, "电脑") || strings.Contains(g, "想不开") {
				t.Errorf("查询 %q 带出不相干的 %q", q, g)
			}
		}
	}
}

// 概念扩展来的命中，分数要低于正文里真出现查询词的命中。
func TestHumanConceptRecallConceptHitScoresLower(t *testing.T) {
	if lit, con := scoreFuzzyMatch("失眠 一周", "失眠一周"), scoreFuzzyMatch("失眠 一周", "熬夜一周"); !(con > 0 && con < lit) {
		t.Errorf("scoreFuzzyMatch: 概念命中 %v 应低于字面命中 %v 且大于 0", con, lit)
	}
	// 两条正文同样长（都是 3 个词）、各词词频相同，差别只在命中是字面还是靠概念扩展。
	texts := []string{"失眠一周", "熬夜一周", "量子力学", "天气很好", "今天吃面"}
	dir, key := conceptVault(t, texts)
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	q := "失眠 一周"
	qToks := tokenizeLocal(q)
	expQ := expandConceptTokens(qToks)
	score := map[string]float64{}
	for id, r := range snap.byID {
		score[r["text"]] = scoreBM25Record(q, qToks, expQ, id, r["text"], snap)
	}
	if !(score["熬夜一周"] > 0 && score["熬夜一周"] < score["失眠一周"]) {
		t.Errorf("BM25: 概念命中 %v 应低于字面命中 %v 且大于 0", score["熬夜一周"], score["失眠一周"])
	}
}

// 扩展出来的词必须是整词：不再带出多字词的二字片段。
func TestExpandConceptTokensWholeTermsOnly(t *testing.T) {
	exp := expandConceptTokens(tokenizeLocal("失眠"))
	for _, bad := range []string{"睡不", "不着", "休息", "rest"} {
		if exp[bad] {
			t.Errorf("扩展结果不该含 %q", bad)
		}
	}
	if !exp["睡不着"] || !exp["insomnia"] {
		t.Errorf("扩展结果应含整词 睡不着 与 insomnia：%v", exp)
	}
}
