package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// analyze：只按标签算。它读 spec、labels.tsv、scores.tsv，从不打开 key.sealed（三盲）。
// 结论写进 conclusion.txt；已有结论就不许重算（防事后换种子/换次数挑结果）。

const trialConclusionFile = "conclusion.txt"

type trialAnalyzeOpts struct {
	root, id, scores, specSHA string
}

// parseTrialScores reads `label<TAB>score[<TAB>ignored...]`; '#' lines, blanks and one
// `label<TAB>score` header line are skipped.
func parseTrialScores(raw string, known []string) (map[string][]float64, error) {
	ok := map[string]bool{}
	for _, l := range known {
		ok[l] = true
	}
	got := map[string][]float64{}
	for i, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 2 {
			return nil, fmt.Errorf("scores 第 %d 行要 label<TAB>score: %q", i+1, line)
		}
		if f[0] == "label" && len(got) == 0 {
			if _, perr := strconv.ParseFloat(strings.TrimSpace(f[1]), 64); perr != nil {
				continue
			}
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(f[1]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("scores 第 %d 行分数不是有限数字: %q", i+1, f[1])
		}
		if !ok[f[0]] {
			return nil, fmt.Errorf("scores 第 %d 行出现未知标签 %q（只认 %s）", i+1, f[0], strings.Join(known, ","))
		}
		got[f[0]] = append(got[f[0]], v)
	}
	return got, nil
}

// trialGroups turns labels into the two compared groups. With A/A, the single label is
// compared against the pooled twins, and the twins are compared with each other for noise.
func trialGroups(l trialLabels, by map[string][]float64) (in trialInput, g1, g2 string) {
	if len(l.Pair) == 2 {
		in.G1, in.G2 = by[l.Singles[0]], append(append([]float64{}, by[l.Pair[0]]...), by[l.Pair[1]]...)
		in.T1, in.T2 = by[l.Pair[0]], by[l.Pair[1]]
		return in, l.Singles[0], l.Pair[0] + "+" + l.Pair[1]
	}
	in.G1, in.G2 = by[l.Labels[0]], by[l.Labels[1]]
	return in, l.Labels[0], l.Labels[1]
}

func trialCounts(l trialLabels, by map[string][]float64, n int) (string, error) {
	short := ""
	for _, lab := range l.Labels {
		switch c := len(by[lab]); {
		case c > n:
			return "", fmt.Errorf("标签 %s 有 %d 个样本，多于预注册的 %d：不许看完数据再加样本", lab, c, n)
		case c < n:
			short += fmt.Sprintf(" %s(%d/%d)", lab, c, n)
		}
	}
	return short, nil
}

func trialFmtGroup(name string, x []float64) string {
	return fmt.Sprintf("%s(n=%d,mean=%.6g)", name, len(x), trialMean(x))
}

func trialConclusionText(s trialPubSpec, l trialLabels, scoresSHA, sha string, in trialInput, g1, g2 string, r trialResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "trial: %s\nspec_sha256: %s\nkey_commit: %s\nscores_sha256: %s\n", s.ID, sha, l.KeyCommit, scoresSHA)
	fmt.Fprintf(&b, "perms: %d\nperm_seed: %d\nalpha: %g\nmin_effect: %g\ndirection: %s\n", s.Perms, s.PermSeed, in.Alpha, in.MinEffect, s.WinRule.Direction)
	fmt.Fprintf(&b, "groups: %s vs %s\n", trialFmtGroup(g1, in.G1), trialFmtGroup(g2, in.G2))
	fmt.Fprintf(&b, "diff(%s-%s): %.6g\nci95: [%.6g, %.6g]\np_value: %.6g\n", g1, g2, r.Diff, r.Lo, r.Hi, r.P)
	if r.HasAA {
		fmt.Fprintf(&b, "aa_noise: |%s-%s|=%.6g (aa_p=%.4g)\n", l.Pair[0], l.Pair[1], math.Abs(r.AADiff), r.AAP)
		if r.AAP < in.Alpha {
			b.WriteString("aa_warning: A/A 两边其实一样却显出差别，评分流程可能有系统偏差，结论请谨慎\n")
		}
	}
	fmt.Fprintf(&b, "verdict: %s\n", r.Verdict)
	if r.Verdict == "WIN" {
		w := g2
		if r.WinnerIsG1 {
			w = g1
		}
		fmt.Fprintf(&b, "winner_label: %s\n", w)
	}
	fmt.Fprintf(&b, "note: %s\n", r.Note)
	b.WriteString("scope: 只测软件/界面/文字/流程，不做医疗疗效试验\n")
	return b.String()
}

func runTrialAnalyze(o trialAnalyzeOpts, out io.Writer) (code int, err error) {
	s, sha, err := loadTrialSpec(o.root, o.id, o.specSHA)
	if err != nil {
		return 1, err
	}
	if stray := trialStrayIn(o.root, o.id); len(stray) > 0 {
		return 1, fmt.Errorf("统计者目录里不许有未知文件或密封件 %v：只认 spec.json/spec.sha256/labels.tsv/ledger.log/conclusion.txt/blind/；钥匙与分发者文件要放在 trials/ 之外，scores 表也请放在试验目录外（三盲）", stray)
	}
	if _, serr := os.Stat(trialFilePath(o.root, o.id, trialConclusionFile)); serr == nil {
		return 1, errors.New("结论已经写下，不许重算；要重做请新开一个 trial id")
	}
	es, _, err := trialLedgerRead(o.root, o.id)
	if err != nil {
		return 1, err
	}
	if pin := trialLedgerFind(es, "analyze"); pin != nil {
		return 1, fmt.Errorf("账里已钉死第一次 analyze（perm_seed=%s perms=%s 结论哈希=%s）：不许换种子重算；结论文件丢了请从备份还原", pin.Get("perm_seed"), pin.Get("perms"), pin.Get("conclusion_sha256"))
	}
	lraw, err := os.ReadFile(trialFilePath(o.root, o.id, "labels.tsv"))
	if err != nil {
		return 1, fmt.Errorf("还没 assign（缺 labels.tsv）: %w", err)
	}
	l, err := parseTrialLabels(string(lraw))
	if err != nil {
		return 1, err
	}
	sraw, err := os.ReadFile(o.scores)
	if err != nil {
		return 1, err
	}
	by, err := parseTrialScores(string(sraw), l.Labels)
	if err != nil {
		return 1, err
	}
	short, err := trialCounts(l, by, s.NPerArm)
	if err != nil {
		return 1, err
	}
	if short != "" {
		fmt.Fprintf(out, "不够判：样本没收齐（已收/预注册）:%s；不写结论，收齐后再 analyze\n", short)
		return 3, nil
	}
	in, g1, g2 := trialGroups(l, by)
	in.Alpha, in.MinEffect, in.LowerIsBetr = s.WinRule.Alpha, s.WinRule.MinEffect, s.WinRule.Direction == "lower_better"
	in.Perms, in.Seed = s.Perms, uint64(s.PermSeed)
	r := trialDecide(in)
	if r.Verdict == "INSUFFICIENT" {
		fmt.Fprintln(out, r.Note)
		return 3, nil
	}
	text := trialConclusionText(s, l, trialSHA(sraw), sha, in, g1, g2, r)
	if err := os.WriteFile(trialFilePath(o.root, o.id, trialConclusionFile), []byte(text), 0o644); err != nil {
		return 1, err
	}
	head, err := trialLedgerAppend(o.root, o.id, "analyze", "conclusion_sha256", trialSHA([]byte(text)),
		"perm_seed", strconv.FormatInt(s.PermSeed, 10), "perms", strconv.Itoa(s.Perms), "scores_sha256", trialSHA(sraw))
	if err != nil {
		return 1, err
	}
	fmt.Fprint(out, text)
	fmt.Fprintf(out, "ledger_head: %s\n（请另记一份 ledger_head；账与结论哈希已钉死，之后换种子重算或改结论都会被拒）\n", head)
	return 0, nil
}
