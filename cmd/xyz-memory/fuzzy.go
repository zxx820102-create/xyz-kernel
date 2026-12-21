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
	{"同步", "云盘", "设备", "共享", "换电脑", "搬家", "带走", "sync", "cloud", "device", "share", "portable"},
	{"失眠", "睡不着", "熬夜", "睡眠", "休息", "sleep", "insomnia", "rest"},
	{"焦虑", "难过", "压力", "低谷", "孤独", "害怕", "anxiety", "stress", "sad", "lonely"},
	{"温暖", "感恩", "陪伴", "朋友", "love", "warmth", "gratitude", "friend"},
	{"决定", "选择", "约定", "承诺", "决策", "decision", "choice", "promise", "commit"},
	{"交接", "接续", "连续", "接力", "传承", "handoff", "continuity", "lineage"},
	{"卡住", "报错", "打不开", "失败", "闪退", "stuck", "error", "crash", "fail"},
	{"工作", "项目", "时间", "成本", "效率", "work", "project", "time", "cost"},
}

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

func tokenSetMatchesTerm(toks map[string]bool, term string) bool {
	if toks[term] {
		return true
	}
	sub := tokenizeLocal(term)
	if len(sub) == 0 {
		return false
	}
	for t := range sub {
		if !toks[t] {
			return false
		}
	}
	return true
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
				for sub := range tokenizeLocal(term) {
					expanded[sub] = true
				}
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
	hits := 0
	for t := range docToks {
		if expQ[t] {
			hits++
		}
	}
	if hits == 0 {
		return 0
	}
	score := float64(hits) / float64(len(qToks))
	if score > 1.0 {
		score = 1.0
	}
	return score
}
