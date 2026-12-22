package main

import (
	"strings"
	"unicode"
)

// bilingualConceptGroups bridges everyday Chinese and English concepts locally with
// zero external dependencies so cross-language recall works offline in xyz-memory.
var bilingualConceptGroups = [][]string{
	{"记忆", "memory", "memories", "recall", "vault"},
	{"加密", "密文", "encrypt", "encrypted", "cipher", "aes"},
	{"撤回", "遗忘", "删除", "revoke", "withdraw", "forget"},
	{"进化", "演化", "evolve", "evolution", "spiral"},
	{"互助", "疗愈", "帮助", "care", "heal", "healing", "help"},
	{"心愿", "许愿", "wish", "wishes"},
	{"备份", "导出", "迁移", "backup", "export", "migrate"},
	{"隐私", "私密", "主权", "privacy", "private", "sovereign"},
	{"安全", "验真", "签名", "security", "verify", "signature"},
	{"搜索", "检索", "查找", "search", "find", "query"},
	{"代码", "源码", "程序", "缺陷", "code", "source", "bug", "fix"},
	{"计划", "路线", "目标", "规划", "plan", "roadmap", "goal", "milestone"},
	{"笔记", "日志", "记录", "备忘", "note", "notes", "journal", "memo"},
	{"会议", "纪要", "总结", "复盘", "meeting", "summary", "review", "recap"},
	{"钥匙", "密钥", "恢复", "口令", "key", "keys", "recovery", "password"},
	{"家庭", "家人", "健康", "生活", "family", "home", "health", "life"},
	{"学习", "研究", "论文", "知识", "study", "learn", "research", "paper"},
	{"同步", "云盘", "设备", "共享", "换电脑", "sync", "cloud", "device", "share", "portable"},
	// 下面几组只放含义单一的词。rest/commit/time/work/love/stress/sleep/睡眠/promise/crash、压力/时间/工作/项目/选择/朋友，
	// 以及 搬家/带走 都是一词多义或太常用（REST API、git commit、压力测试、time.sleep、电脑睡眠模式、JS Promise、car crash、搬家具/带走猫），
	// 卡住/stuck（程序卡住、人生卡住）、决策/decision（决策树 decision tree）、低谷（流量低谷、人生低谷）也一样，
	// 放进来会把不相干的句子、甚至私人情绪日记带出来，所以不收。
	{"失眠", "睡不着", "熬夜", "sleepless", "insomnia"},
	{"焦虑", "难过", "孤独", "害怕", "anxiety", "anxious", "sad", "lonely"},
	{"温暖", "感恩", "陪伴", "warmth", "gratitude", "grateful"},
	{"决定", "约定", "承诺"},
	{"交接", "接续", "接力", "传承", "handoff", "lineage"},
	{"报错", "打不开", "闪退", "error"},
}

// conceptHitWeight: 靠概念扩展命中的词，权重低于正文里直接出现查询词的命中。
const conceptHitWeight = 0.5

// conceptPhrases: 概念组里三个字以上的纯汉字词（睡不着、打不开、换电脑）。正文是按二字片段切的，
// 这些词要整串连着出现才算一个词，所以 tokenizeLocal 在汉字段里看到整串时单独记一个词。
var conceptPhrases = func() []string {
	var out []string
	for _, g := range bilingualConceptGroups {
		for _, term := range g {
			rs := []rune(term)
			if len(rs) < 3 {
				continue
			}
			han := true
			for _, r := range rs {
				if !unicode.Is(unicode.Han, r) {
					han = false
					break
				}
			}
			if han {
				out = append(out, term)
			}
		}
	}
	return out
}()

func tokenizeLocal(s string) map[string]bool {
	out := map[string]bool{}
	var word strings.Builder
	var cjk []rune

	flushWord := func() {
		if word.Len() >= 2 {
			out[word.String()] = true
		}
		word.Reset()
	}
	flushCJK := func() {
		for i := 0; i < len(cjk); i++ {
			if len(cjk) == 1 {
				out[string(cjk[i])] = true
			}
			if i+1 < len(cjk) {
				out[string(cjk[i:i+2])] = true
			}
		}
		if len(cjk) >= 3 {
			run := string(cjk)
			for _, p := range conceptPhrases {
				if strings.Contains(run, p) {
					out[p] = true
				}
			}
		}
		cjk = cjk[:0]
	}

	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word.WriteRune(r)
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return out
}

// tokenSetMatchesTerm 只认整词：term 本身是一个词（二字汉字、英文词、或 conceptPhrases 里的整串）才算。
func tokenSetMatchesTerm(toks map[string]bool, term string) bool {
	return toks[term]
}

func expandConceptTokens(toks map[string]bool) map[string]bool {
	expanded := make(map[string]bool, len(toks)+8)
	for t := range toks {
		expanded[t] = true
	}
	for _, grp := range bilingualConceptGroups {
		matched := false
		for _, term := range grp {
			if tokenSetMatchesTerm(toks, term) {
				matched = true
				break
			}
		}
		if matched {
			for _, term := range grp {
				expanded[term] = true
			}
		}
	}
	return expanded
}

// scoreFuzzyMatch returns >0 when text matches query either by exact substring (score 2.0)
// or by local offline bilingual/CJK-bigram token overlap (score in (0, 1.0]).
func scoreFuzzyMatch(query, text string) float64 {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 1.0
	}
	lowerText := strings.ToLower(text)
	if strings.Contains(lowerText, q) {
		return 2.0
	}
	qToks := tokenizeLocal(q)
	if len(qToks) == 0 {
		return 0
	}
	expQ := expandConceptTokens(qToks)
	docToks := tokenizeLocal(lowerText)
	hits := 0.0
	for t := range docToks {
		if !expQ[t] {
			continue
		}
		if qToks[t] {
			hits++
		} else {
			hits += conceptHitWeight
		}
	}
	if hits == 0 {
		return 0
	}
	score := hits / float64(len(qToks))
	if score > 1.0 {
		score = 1.0
	}
	return score
}
