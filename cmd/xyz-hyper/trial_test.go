package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const trialTestSpec = `{
  "id": "%s",
  "hypothesis": "暖心页 390 宽修后比修前更好读",
  "primary_readout": "评分者 1-7 分的可读性",
  "n_per_arm": 8,
  "win_rule": {"direction": "higher_better", "alpha": 0.05, "min_effect": 0.5},
  "arms": [
    {"name": "page-old", "desc": "修前", "text": "第一版：这是页面甲的正文。"},
    {"name": "page-new", "desc": "修后", "text": "第二版：这是页面乙的正文。"}
  ],
  "aa": %t
}`

func trialRunT(t *testing.T, root string, args ...string) (string, string, int) {
	t.Helper()
	var out, errw bytes.Buffer
	code := runTrial(args, root, &out, &errw)
	return out.String(), errw.String(), code
}

func trialSetup(t *testing.T, id string, aa bool, seed string) string {
	t.Helper()
	root := t.TempDir()
	sp := filepath.Join(root, "spec.json")
	if err := os.WriteFile(sp, []byte(fmt.Sprintf(trialTestSpec, id, aa)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, e, c := trialRunT(t, root, "register", "--spec", sp, "--nonce", "fixedsalt"); c != 0 {
		t.Fatalf("register: %s", e)
	}
	if _, e, c := trialRunT(t, root, "assign", "--id", id, "--seed", seed, "--nonce", "fixednonce"); c != 0 {
		t.Fatalf("assign: %s", e)
	}
	return root
}

// trialUnblindArgs builds `unblind` args with the ledger head the analyst would have handed
// to the key holder (the hash of the ledger's analyze line), if the ledger has one yet.
func trialUnblindArgs(root, id string, extra ...string) []string {
	args := []string{"unblind", "--id", id}
	if es, _, err := trialLedgerRead(root, id); err == nil {
		if p := trialLedgerFind(es, "analyze"); p != nil {
			args = append(args, "--ledger-head", p.Hash)
		}
	}
	return append(args, extra...)
}

func trialLabelsOf(t *testing.T, root, id string) trialLabels {
	t.Helper()
	raw, err := os.ReadFile(trialFilePath(root, id, "labels.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := parseTrialLabels(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// trialWriteScores writes n scores for every label; mean(label) comes from means.
func trialWriteScores(t *testing.T, root string, labels []string, means map[string]float64, n int) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("label\tscore\n")
	r := &simRNG{s: 77}
	for _, l := range labels {
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "%s\t%.4f\n", l, means[l]+(r.float()-0.5))
		}
	}
	p := filepath.Join(root, "scores.tsv")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTrialEndToEndAndUnblind(t *testing.T) {
	root := trialSetup(t, "e2e", false, "42")
	l := trialLabelsOf(t, root, "e2e")
	// 让 X1 明显更高
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3}, 8)
	out, e, c := trialRunT(t, root, "analyze", "--id", "e2e", "--scores", sc)
	if c != 0 || !strings.Contains(out, "verdict: WIN") || !strings.Contains(out, "winner_label: "+l.Labels[0]) {
		t.Fatalf("analyze code=%d out=%s err=%s", c, out, e)
	}
	if strings.Contains(out, "page-old") || strings.Contains(out, "page-new") {
		t.Fatal("analyze 输出泄露了版本名")
	}
	uo, e, c := trialRunT(t, root, trialUnblindArgs(root, "e2e")...)
	if c != 0 || !strings.Contains(uo, "page-") {
		t.Fatalf("unblind code=%d out=%s err=%s", c, uo, e)
	}
	raw, _ := os.ReadFile(trialFilePath(root, "e2e", trialConclusionFile))
	if !strings.HasSuffix(string(raw), uo) || !strings.Contains(string(raw), trialUnblindMarker) {
		t.Fatalf("揭盲没写在结论文件末尾:\n%s", raw)
	}
	if _, _, c := trialRunT(t, root, trialUnblindArgs(root, "e2e")...); c == 0 {
		t.Fatal("重复揭盲应被拒")
	}
}

func TestTrialSameSeedSameOutput(t *testing.T) {
	read := func(root, name string) string {
		path := trialFilePath(root, "det", name)
		if name == "key.sealed" {
			path = trialDistributorPath(root, "det", name)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var concl [2]string
	var keys, labs, sheets [2]string
	for i := 0; i < 2; i++ {
		root := trialSetup(t, "det", true, "9")
		l := trialLabelsOf(t, root, "det")
		sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 4, l.Labels[2]: 4}, 8)
		if _, e, c := trialRunT(t, root, "analyze", "--id", "det", "--scores", sc); c != 0 {
			t.Fatal(e)
		}
		concl[i], keys[i], labs[i], sheets[i] = read(root, trialConclusionFile), read(root, "key.sealed"), read(root, "labels.tsv"), read(root, "blind/rater-sheet.tsv")
	}
	if concl[0] != concl[1] || keys[0] != keys[1] || labs[0] != labs[1] || sheets[0] != sheets[1] {
		t.Fatal("同种子应得同输出")
	}
	seen := map[string]bool{}
	for s := 1; s <= 12; s++ {
		k := buildTrialKey(mustSpec(t, true), "x", int64(s), "n")
		seen[fmt.Sprint(k.Mapping)] = true
	}
	if len(seen) < 4 {
		t.Fatalf("不同种子应给出不同分配，12 个种子只见 %d 种", len(seen))
	}
}

func mustSpec(t *testing.T, aa bool) trialSpec {
	t.Helper()
	s, err := parseTrialSpec([]byte(fmt.Sprintf(trialTestSpec, "m", aa)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTrialSpecTamperRejected(t *testing.T) {
	root := trialSetup(t, "tam", false, "1")
	l := trialLabelsOf(t, root, "tam")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3}, 8)
	specPath := trialFilePath(root, "tam", "spec.json")
	orig, _ := os.ReadFile(specPath)
	edit := func(p string, b []byte) {
		_ = os.Chmod(p, 0o644)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit(specPath, bytes.Replace(orig, []byte(`"alpha": 0.05`), []byte(`"alpha": 0.5`), 1))
	for _, cmd := range [][]string{{"analyze", "--id", "tam", "--scores", sc}, {"unblind", "--id", "tam"}} {
		if _, e, c := trialRunT(t, root, cmd...); c == 0 || !strings.Contains(e, "spec 被改动") {
			t.Fatalf("%s 应因 spec 被改动而拒绝, code=%d err=%s", cmd[0], c, e)
		}
	}
	// 连登记的哈希文件一起改：labels.tsv 里 assign 时的哈希仍会拆穿
	edit(trialFilePath(root, "tam", "spec.sha256"), []byte(trialSHA(bytes.Replace(orig, []byte(`"alpha": 0.05`), []byte(`"alpha": 0.5`), 1))+"\n"))
	if _, e, c := trialRunT(t, root, "analyze", "--id", "tam", "--scores", sc); c == 0 || !strings.Contains(e, "spec 被改动") {
		t.Fatalf("连哈希文件一起改也应被拒, code=%d err=%s", c, e)
	}
	// 还原后恢复正常，且 --spec-sha 与登记值不符时拒绝
	edit(specPath, orig)
	edit(trialFilePath(root, "tam", "spec.sha256"), []byte(trialSHA(orig)+"\n"))
	if _, e, c := trialRunT(t, root, "analyze", "--id", "tam", "--scores", sc, "--spec-sha", "deadbeef"); c == 0 {
		t.Fatalf("--spec-sha 不符应拒, err=%s", e)
	}
	if _, e, c := trialRunT(t, root, "analyze", "--id", "tam", "--scores", sc); c != 0 {
		t.Fatalf("还原后应能 analyze: %s", e)
	}
}

func TestTrialUnblindBeforeAnalyzeRefused(t *testing.T) {
	root := trialSetup(t, "ub", false, "3")
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "ub")...); c == 0 || !strings.Contains(e, "analyze") {
		t.Fatalf("未 analyze 不许揭盲, code=%d err=%s", c, e)
	}
	// 样本不足：不写结论，所以仍不许揭盲
	l := trialLabelsOf(t, root, "ub")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3}, 5)
	out, _, c := trialRunT(t, root, "analyze", "--id", "ub", "--scores", sc)
	if c != 3 || !strings.Contains(out, "不够判") {
		t.Fatalf("样本不足应明说不够判(code 3), code=%d out=%s", c, out)
	}
	if _, _, c := trialRunT(t, root, trialUnblindArgs(root, "ub")...); c == 0 {
		t.Fatal("不够判时没有结论，仍不许揭盲")
	}
}

func TestTrialAnalyzeNeverNeedsKey(t *testing.T) {
	root := trialSetup(t, "nk", true, "8")
	l := trialLabelsOf(t, root, "nk")
	away := filepath.Join(t.TempDir(), "key.sealed") // 钥匙交给第三方保管
	if err := os.Rename(trialDistributorPath(root, "nk", "key.sealed"), away); err != nil {
		t.Fatal(err)
	}
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 5, l.Labels[2]: 5}, 8)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "nk", "--scores", sc); c != 0 {
		t.Fatalf("没有钥匙也应能 analyze: %s", e)
	}
	if _, _, c := trialRunT(t, root, trialUnblindArgs(root, "nk")...); c == 0 {
		t.Fatal("钥匙不在时 unblind 应失败")
	}
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "nk", "--key-file", away)...); c != 0 {
		t.Fatalf("第三方把钥匙交回后应能揭盲: %s", e)
	}
}

func TestTrialKeyReplacedRefused(t *testing.T) {
	root := trialSetup(t, "kr", false, "8")
	l := trialLabelsOf(t, root, "kr")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3}, 8)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "kr", "--scores", sc); c != 0 {
		t.Fatal(e)
	}
	kp := trialDistributorPath(root, "kr", "key.sealed")
	raw, _ := os.ReadFile(kp)
	_ = os.Chmod(kp, 0o644)
	_ = os.WriteFile(kp, bytes.Replace(raw, []byte("page-old"), []byte("page-xxx"), 1), 0o644)
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "kr")...); c == 0 || !strings.Contains(e, "承诺哈希") {
		t.Fatalf("钥匙被换应拒, code=%d err=%s", c, e)
	}
}

func TestTrialGuards(t *testing.T) {
	root := trialSetup(t, "gd", false, "2")
	l := trialLabelsOf(t, root, "gd")
	if _, _, c := trialRunT(t, root, "assign", "--id", "gd", "--seed", "3"); c == 0 {
		t.Fatal("不许重贴标签")
	}
	sp := filepath.Join(root, "spec.json")
	if _, _, c := trialRunT(t, root, "register", "--spec", sp); c == 0 {
		t.Fatal("同 id 不许覆盖登记")
	}
	extra := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3}, 9)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "gd", "--scores", extra); c == 0 || !strings.Contains(e, "多于预注册") {
		t.Fatalf("样本多于预注册应拒, code=%d err=%s", c, e)
	}
	bad := filepath.Join(root, "bad.tsv")
	_ = os.WriteFile(bad, []byte("page-old\t5\n"), 0o644)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "gd", "--scores", bad); c == 0 || !strings.Contains(e, "未知标签") {
		t.Fatalf("分数表里出现版本名应拒, code=%d err=%s", c, e)
	}
}

func TestTrialMaterialOnlyLabelsAndLeakCheck(t *testing.T) {
	root := trialSetup(t, "mat", true, "4")
	l := trialLabelsOf(t, root, "mat")
	if len(l.Labels) != 3 || len(l.Pair) != 2 || len(l.Singles) != 1 {
		t.Fatalf("A/A 应有 3 个标签其中 2 个孪生: %+v", l)
	}
	var all strings.Builder
	_ = filepath.WalkDir(trialFilePath(root, "mat", "blind"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			all.WriteString(p + string(b))
		}
		return nil
	})
	for _, bad := range []string{"page-old", "page-new", "修前", "修后"} {
		if strings.Contains(all.String(), bad) {
			t.Fatalf("评分材料里不该出现 %q", bad)
		}
	}
	for _, lab := range l.Labels {
		if _, err := os.Stat(trialFilePath(root, "mat", "blind/"+lab+"/material.txt")); err != nil {
			t.Fatalf("标签 %s 缺材料: %v", lab, err)
		}
	}
	// 材料里写了版本名 -> assign 拒绝
	r2 := t.TempDir()
	spec := strings.Replace(fmt.Sprintf(trialTestSpec, "leak", false), "第一版：", "page-old 第一版：", 1)
	sp := filepath.Join(r2, "s.json")
	_ = os.WriteFile(sp, []byte(spec), 0o644)
	trialRunT(t, r2, "register", "--spec", sp, "--nonce", "s2")
	if _, e, c := trialRunT(t, r2, "assign", "--id", "leak", "--seed", "1"); c == 0 || !strings.Contains(e, "泄露") {
		t.Fatalf("材料含版本名应拒, code=%d err=%s", c, e)
	}
}

func TestTrialAAEqualFlaggedNoDiff(t *testing.T) {
	root := trialSetup(t, "aa", true, "6")
	l := trialLabelsOf(t, root, "aa")
	// 两个孪生之间差得比 A/B 还大 -> 差别小于噪声＝没差别
	means := map[string]float64{l.Singles[0]: 5.2, l.Pair[0]: 4.0, l.Pair[1]: 6.4}
	sc := trialWriteScores(t, root, l.Labels, means, 8)
	out, e, c := trialRunT(t, root, "analyze", "--id", "aa", "--scores", sc)
	if c != 0 || !strings.Contains(out, "verdict: NO_DIFF_NOISE") || !strings.Contains(out, "aa_noise") {
		t.Fatalf("应判差别小于噪声 code=%d out=%s err=%s", c, out, e)
	}
}

// 合成数据：每个种子一份正态样本。
func trialNormal(r *simRNG, n int, mean, sd float64) []float64 {
	x := make([]float64, n)
	for i := range x {
		u1, u2 := 1-r.float(), r.float()
		x[i] = mean + sd*math.Sqrt(-2*math.Log(u1))*math.Cos(2*math.Pi*u2)
	}
	return x
}

func TestTrialAAMostPValuesAbove005(t *testing.T) {
	const seeds = 300
	above := 0
	for s := 1; s <= seeds; s++ {
		r := &simRNG{s: uint64(s) * 7919}
		_, p := trialPermP(trialNormal(r, 20, 5, 1), trialNormal(r, 20, 5, 1), 1000, uint64(s))
		if p > 0.05 {
			above++
		}
	}
	if frac := float64(above) / seeds; frac < 0.90 {
		t.Fatalf("A/A 同分布下 p>0.05 的比例 %.3f 太低（应约 0.95）", frac)
	}
}

func TestTrialClearDifferenceSmallP(t *testing.T) {
	for s := 1; s <= 30; s++ {
		r := &simRNG{s: uint64(s) * 104729}
		a, b := trialNormal(r, 20, 5, 1), trialNormal(r, 20, 7, 1)
		res := trialDecide(trialInput{G1: a, G2: b, Alpha: 0.05, Perms: 4000, Seed: uint64(s)})
		if res.P >= 0.01 || res.Verdict != "WIN" || res.WinnerIsG1 {
			t.Fatalf("seed %d: 明显差异应 p<0.01 且判 G2 胜: %+v", s, res)
		}
		if !(res.Lo < res.Diff && res.Diff < res.Hi) {
			t.Fatalf("seed %d: 区间应包住差值: %+v", s, res)
		}
	}
}

func TestTrialTinySampleSaysInsufficient(t *testing.T) {
	res := trialDecide(trialInput{G1: []float64{1, 2, 3}, G2: []float64{7, 8, 9}, Alpha: 0.05, Perms: 1000, Seed: 1})
	if res.Verdict != "INSUFFICIENT" {
		t.Fatalf("每组 3 个、alpha=.05 永远判不出，应明说不够判: %+v", res)
	}
	spec := fmt.Sprintf(trialTestSpec, "tiny", false)
	if _, err := parseTrialSpec([]byte(strings.Replace(spec, `"n_per_arm": 8`, `"n_per_arm": 3`, 1))); err == nil {
		t.Fatal("register 阶段就该拒绝注定不够判的 n_per_arm")
	}
}

func TestTrialSpecValidation(t *testing.T) {
	base := fmt.Sprintf(trialTestSpec, "v1", false)
	cases := map[string]string{
		"一个 arm": strings.Replace(base, `{"name": "page-new", "desc": "修后", "text": "第二版：这是页面乙的正文。"}`, ``, 1),
		"未知字段":   strings.Replace(base, `"aa": false`, `"aa": false, "cure_rate": 1`, 1),
		"坏 id":   strings.Replace(base, `"id": "v1"`, `"id": "../x"`, 1),
		"方向":     strings.Replace(base, "higher_better", "bigger", 1),
	}
	for name, s := range cases {
		if _, err := parseTrialSpec([]byte(s)); err == nil {
			t.Errorf("%s 应被拒绝", name)
		}
	}
	if _, err := parseTrialSpec([]byte(base)); err != nil {
		t.Fatal(err)
	}
}

func TestTrialUsage(t *testing.T) {
	if _, e, c := trialRunT(t, t.TempDir()); c != 2 || !strings.Contains(e, "register") {
		t.Fatalf("无子命令应给用法 code=%d", c)
	}
	if _, _, c := trialRunT(t, t.TempDir(), "assign", "--id", "x"); c != 2 {
		t.Fatal("assign 缺 --seed 应是用法错误")
	}
}
