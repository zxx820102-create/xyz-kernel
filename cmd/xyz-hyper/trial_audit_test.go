package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 非作者核验员（Opus）退回 BT1 时的三个攻击加两个旁支，这里逐个复现并要求"现在被拒"。

// trialForgeLedger rewrites the ledger with a valid hash chain after `fix` edited each
// entry: the strongest attacker, who can re-make every file in the trial folder.
func trialForgeLedger(t *testing.T, root, id string, fix func(*trialLedgerEntry)) {
	t.Helper()
	p := trialFilePath(root, id, trialLedgerName)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	prev := "genesis"
	for i, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		e, err := parseTrialLedgerLine(line)
		if err != nil {
			t.Fatal(err)
		}
		fix(&e)
		l, h := trialLedgerLine(prev, i+1, e)
		out.WriteString(l + "\n")
		prev = h
	}
	if err := os.WriteFile(p, []byte(out.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func trialSetKV(e *trialLedgerEntry, k, v string) {
	for i := 0; i+1 < len(e.KV); i += 2 {
		if e.KV[i] == k {
			e.KV[i+1] = v
		}
	}
}

func trialWriteFile(t *testing.T, p string, b []byte) {
	t.Helper()
	_ = os.Chmod(p, 0o644)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func trialAnalyzed(t *testing.T, id string, aa bool) (root string, l trialLabels, sc string) {
	t.Helper()
	root = trialSetup(t, id, aa, "11")
	l = trialLabelsOf(t, root, id)
	means := map[string]float64{}
	for i, lab := range l.Labels {
		means[lab] = 3 + float64(i)
	}
	sc = trialWriteScores(t, root, l.Labels, means, 8)
	return
}

// H1：统计者必读的公开 spec 里不能有材料原文/路径/版本名，也不能有能和 blind/Xn 对上的哈希。
func TestTrialH1PublicSpecHidesMaterial(t *testing.T) {
	root := t.TempDir()
	mat := filepath.Join(root, "materials")
	_ = os.MkdirAll(mat, 0o755)
	oldB, newB := []byte("<p>甲版页面正文 alpha</p>"), []byte("<p>乙版页面正文 beta</p>")
	_ = os.WriteFile(filepath.Join(mat, "left.html"), oldB, 0o644)
	_ = os.WriteFile(filepath.Join(mat, "right.html"), newB, 0o644)
	spec := `{"id":"h1","hypothesis":"h","primary_readout":"r","n_per_arm":8,
	  "win_rule":{"direction":"higher_better","alpha":0.05,"min_effect":0},
	  "arms":[{"name":"warm-old","desc":"修前","path":"materials/left.html"},{"name":"warm-new","desc":"修后","path":"materials/right.html"}],"aa":true}`
	sp := filepath.Join(root, "spec.json")
	_ = os.WriteFile(sp, []byte(spec), 0o644)
	if _, e, c := trialRunT(t, root, "register", "--spec", sp); c != 0 {
		t.Fatal(e)
	}
	pub, _ := os.ReadFile(trialFilePath(root, "h1", "spec.json"))
	for _, secret := range []string{"warm-old", "warm-new", "修前", "修后", "left.html", "right.html", "materials", "甲版", "乙版", trialSHA(oldB), trialSHA(newB)} {
		if bytes.Contains(pub, []byte(secret)) {
			t.Fatalf("公开 spec 里不该出现 %q:\n%s", secret, pub)
		}
	}
	if _, e, c := trialRunT(t, root, "assign", "--id", "h1", "--seed", "5"); c != 0 {
		t.Fatal(e)
	}
	// 即使把 blind/Xn 的内容哈希拿去和公开 spec 比，也比不出对应（承诺带盐）
	l := trialLabelsOf(t, root, "h1")
	for _, lab := range l.Labels {
		b, err := os.ReadFile(trialFilePath(root, "h1", "blind/"+lab+"/material.html"))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(pub, []byte(trialSHA(b))) {
			t.Fatalf("标签 %s 的材料哈希出现在公开 spec 里：能比对出对应", lab)
		}
	}
	if kraw, _ := os.ReadFile(trialDistributorPath(root, "h1", "private.sealed")); !bytes.Contains(kraw, []byte("warm-old")) {
		t.Fatal("版本名/材料应在分发者文件里")
	}
}

func TestTrialMaterialSwappedAfterRegisterRefused(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "a.txt"), []byte("版本一"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "b.txt"), []byte("版本二"), 0o644)
	spec := `{"id":"sw","hypothesis":"h","primary_readout":"r","n_per_arm":8,
	  "win_rule":{"direction":"higher_better","alpha":0.05,"min_effect":0},
	  "arms":[{"name":"va","path":"a.txt"},{"name":"vb","path":"b.txt"}],"aa":false}`
	sp := filepath.Join(root, "spec.json")
	_ = os.WriteFile(sp, []byte(spec), 0o644)
	if _, e, c := trialRunT(t, root, "register", "--spec", sp); c != 0 {
		t.Fatal(e)
	}
	_ = os.WriteFile(filepath.Join(root, "b.txt"), []byte("偷换的版本二"), 0o644)
	if _, e, c := trialRunT(t, root, "assign", "--id", "sw", "--seed", "1"); c == 0 || !strings.Contains(e, "承诺") {
		t.Fatalf("登记后换材料应被拒 code=%d err=%s", c, e)
	}
}

// H3：结论写下后改结论文件，揭盲被拒。
func TestTrialH3EditedConclusionRefused(t *testing.T) {
	root, l, sc := trialAnalyzed(t, "h3", false)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "h3", "--scores", sc); c != 0 {
		t.Fatal(e)
	}
	cp := trialFilePath(root, "h3", trialConclusionFile)
	raw, _ := os.ReadFile(cp)
	forged := strings.Replace(string(raw), "verdict: NO_DIFF", "verdict: WIN\nwinner_label: "+l.Labels[0], 1)
	forged = strings.Replace(forged, "verdict: WIN\nwinner_label: "+l.Labels[0]+"\nverdict: WIN", "verdict: WIN", 1)
	trialWriteFile(t, cp, []byte(forged+"# 手改\n"))
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "h3")...); c == 0 || !strings.Contains(e, "钉下的哈希") {
		t.Fatalf("改过的结论不许揭盲 code=%d err=%s", c, e)
	}
	if _, _, c := trialRunT(t, root, "verify", "--id", "h3", "--ledger-head", "x"); c == 0 {
		t.Fatal("verify 应发现结论被改")
	}
}

// H4：挪走结论、换种子重算——种子与次数已预注册进公开 spec，analyze 不再接受这两个参数；
// 挪走结论后无参重跑，也被账里钉死的第一次 analyze 拦住。
func TestTrialH4RerunWithOtherSeedRefused(t *testing.T) {
	root, _, sc := trialAnalyzed(t, "h4", false)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "h4", "--scores", sc); c != 0 {
		t.Fatal(e)
	}
	cp := trialFilePath(root, "h4", trialConclusionFile)
	if err := os.Rename(cp, filepath.Join(t.TempDir(), "moved.txt")); err != nil {
		t.Fatal(err)
	}
	for _, extra := range [][]string{{"--seed", "99"}, {"--perms", "200"}} {
		args := append([]string{"analyze", "--id", "h4", "--scores", sc}, extra...)
		if _, _, c := trialRunT(t, root, args...); c == 0 {
			t.Fatalf("analyze 不该再接受 %v", extra)
		}
	}
	if _, e, c := trialRunT(t, root, "analyze", "--id", "h4", "--scores", sc); c == 0 || !strings.Contains(e, "钉死") {
		t.Fatalf("挪走结论重跑应被拒 code=%d err=%s", c, e)
	}
	if _, _, c := trialRunT(t, root, trialUnblindArgs(root, "h4")...); c == 0 {
		t.Fatal("结论不在时不许揭盲")
	}
}

// N2：删掉账最后一行（analyze 那行，不需要会算哈希）。没有手记的账头就骗得过——
// 所以 unblind 与 verify 必须带 --ledger-head，带了就拒。
func TestTrialN2TruncatedLedgerRefusedWithHead(t *testing.T) {
	root, _, sc := trialAnalyzed(t, "n2", false)
	out, _, c := trialRunT(t, root, "analyze", "--id", "n2", "--scores", sc)
	if c != 0 {
		t.Fatal(out)
	}
	head := strings.Fields(out[strings.Index(out, "ledger_head: ")+len("ledger_head: "):])[0]
	lp := trialFilePath(root, "n2", trialLedgerName)
	lr, _ := os.ReadFile(lp)
	lines := strings.Split(strings.TrimRight(string(lr), "\n"), "\n")
	trialWriteFile(t, lp, []byte(strings.Join(lines[:len(lines)-1], "\n")+"\n"))
	if _, e, c := trialRunT(t, root, "unblind", "--id", "n2"); c == 0 || !strings.Contains(e, "ledger-head") {
		t.Fatalf("unblind 不带账头必须拒 code=%d err=%s", c, e)
	}
	if _, e, c := trialRunT(t, root, "unblind", "--id", "n2", "--ledger-head", head); c == 0 {
		t.Fatalf("账被截尾，带原账头也必须拒: %s", e)
	}
	if _, e, c := trialRunT(t, root, "verify", "--id", "n2", "--ledger-head", head); c == 0 || !strings.Contains(e, "截尾") {
		t.Fatalf("verify 带原账头应识破截尾 code=%d err=%s", c, e)
	}
	// 截尾 + 挪走结论后重跑：次数与种子已预注册，同输入必同输出，重跑只会逐字节还原，没有挑选空间
	cp := trialFilePath(root, "n2", trialConclusionFile)
	before, _ := os.ReadFile(cp)
	if err := os.Rename(cp, filepath.Join(t.TempDir(), "m.txt")); err != nil {
		t.Fatal(err)
	}
	if _, e, c := trialRunT(t, root, "analyze", "--id", "n2", "--scores", sc); c != 0 {
		t.Fatal(e)
	}
	after, _ := os.ReadFile(cp)
	if !bytes.Equal(before, after) {
		t.Fatal("同输入重跑应逐字节相同")
	}
	if _, e, c := trialRunT(t, root, "unblind", "--id", "n2", "--ledger-head", head); c != 0 {
		t.Fatalf("还原后的账头仍是原值，带原账头可揭盲: %s", e)
	}
}

// N3：perms / perm_seed 预注册进公开 spec（perms 不少于 10000），analyze 不再接受它们。
func TestTrialN3PermsPreregistered(t *testing.T) {
	spec := fmt.Sprintf(trialTestSpec, "n3", false)
	if _, err := parseTrialSpec([]byte(strings.Replace(spec, `"aa": false`, `"aa": false, "perms": 200`, 1))); err == nil {
		t.Fatal("perms<10000 应在 register 阶段被拒")
	}
	root := trialSetup(t, "n3", false, "2")
	pub, _ := os.ReadFile(trialFilePath(root, "n3", "spec.json"))
	if !bytes.Contains(pub, []byte(`"perms": 10000`)) || !bytes.Contains(pub, []byte(`"perm_seed": 1`)) {
		t.Fatalf("公开 spec 应写明 perms 与 perm_seed:\n%s", pub)
	}
	l := trialLabelsOf(t, root, "n3")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 5}, 8)
	for _, extra := range [][]string{{"--perms", "200"}, {"--seed", "7"}} {
		if _, _, c := trialRunT(t, root, append([]string{"analyze", "--id", "n3", "--scores", sc}, extra...)...); c != 2 {
			t.Fatalf("analyze 应不接受 %v (usage 2), got %d", extra, c)
		}
	}
	out, e, c := trialRunT(t, root, "analyze", "--id", "n3", "--scores", sc)
	if c != 0 || !strings.Contains(out, "perms: 10000") || !strings.Contains(out, "perm_seed: 1") {
		t.Fatalf("code=%d out=%s err=%s", c, out, e)
	}
	// 篡改公开 spec 里的 perms 会被哈希拒
	pp := trialFilePath(root, "n3", "spec.json")
	trialWriteFile(t, pp, bytes.Replace(pub, []byte(`"perms": 10000`), []byte(`"perms": 10001`), 1))
	if _, _, c := trialRunT(t, root, "verify", "--id", "n3", "--ledger-head", "x"); c == 0 {
		t.Fatal("改 perms 应被拒")
	}
}

// N1：统计者目录里不许有任何密封件：默认放 distributor/<id>/，写进 trials/ 里的路径被拒，
// 已有密封件时 analyze 拒绝运行。
func TestTrialN1SealedFilesNeverInAnalystDir(t *testing.T) {
	root := trialSetup(t, "n1", false, "3")
	for _, f := range []string{"private.sealed", "key.sealed"} {
		if _, err := os.Stat(trialDistributorPath(root, "n1", f)); err != nil {
			t.Fatalf("%s 应在分发者目录: %v", f, err)
		}
	}
	var seen []string
	_ = filepath.WalkDir(trialDir(root, "n1"), func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(p, ".sealed") {
			seen = append(seen, p)
		}
		return nil
	})
	if len(seen) != 0 {
		t.Fatalf("统计者目录里不该有密封件: %v", seen)
	}
	r2 := t.TempDir()
	sp := filepath.Join(r2, "s.json")
	_ = os.WriteFile(sp, []byte(fmt.Sprintf(trialTestSpec, "n1b", false)), 0o644)
	bad := filepath.Join(r2, "trials", "n1b", "private.sealed")
	if _, e, c := trialRunT(t, r2, "register", "--spec", sp, "--private-file", bad); c == 0 || !strings.Contains(e, "trials/") {
		t.Fatalf("private-file 写进 trials/ 应被拒 code=%d err=%s", c, e)
	}
	if _, _, c := trialRunT(t, r2, "register", "--spec", sp); c != 0 {
		t.Fatal("默认位置应能登记")
	}
	if _, e, c := trialRunT(t, r2, "assign", "--id", "n1b", "--seed", "1", "--key-file", filepath.Join(r2, "trials", "n1b", "key.sealed")); c == 0 || !strings.Contains(e, "trials/") {
		t.Fatalf("key-file 写进 trials/ 应被拒 code=%d err=%s", c, e)
	}
	// 有人把钥匙塞进统计者目录：analyze 拒绝运行
	l := trialLabelsOf(t, root, "n1")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 5}, 8)
	kb, _ := os.ReadFile(trialDistributorPath(root, "n1", "key.sealed"))
	trialWriteFile(t, trialFilePath(root, "n1", "key.sealed"), kb)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "n1", "--scores", sc); c == 0 || !strings.Contains(e, "密封件") {
		t.Fatalf("统计者目录里有密封件时 analyze 应拒 code=%d err=%s", c, e)
	}
}

// H2a：spec、spec.sha256、labels.tsv、整本账全部同步重写（最强攻击者）——analyze 拦不住，
// 但钥匙里记着原 spec 的哈希，unblind 拒绝。
func TestTrialH2aAllPublicFilesForgedKeyStillRefuses(t *testing.T) {
	root := trialSetup(t, "h2a", false, "13")
	sp := trialFilePath(root, "h2a", "spec.json")
	orig, _ := os.ReadFile(sp)
	forged := bytes.Replace(orig, []byte(`"alpha": 0.05`), []byte(`"alpha": 0.5`), 1)
	fsha := trialSHA(forged)
	trialWriteFile(t, sp, forged)
	trialWriteFile(t, trialFilePath(root, "h2a", "spec.sha256"), []byte(fsha+"\n"))
	lp := trialFilePath(root, "h2a", "labels.tsv")
	lraw, _ := os.ReadFile(lp)
	lforged := strings.Replace(string(lraw), trialSHA(orig), fsha, 1)
	trialWriteFile(t, lp, []byte(lforged))
	trialForgeLedger(t, root, "h2a", func(e *trialLedgerEntry) {
		trialSetKV(e, "spec_sha256", fsha)
		trialSetKV(e, "labels_sha256", trialSHA([]byte(lforged)))
	})
	l := trialLabelsOf(t, root, "h2a")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3}, 8)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "h2a", "--scores", sc); c != 0 {
		t.Fatalf("全部伪造时 analyze 没有钥匙，拦不住，这是已知边界: %s", e)
	}
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "h2a")...); c == 0 || !strings.Contains(e, "另一份 spec") {
		t.Fatalf("钥匙记着原 spec 哈希，应拒绝揭盲 code=%d err=%s", c, e)
	}
}

// H2b：对调 labels.tsv 里的角色（连账一起重写），unblind 用钥匙里的孪生标记核出来。
func TestTrialH2bSwappedRolesRefusedAtUnblind(t *testing.T) {
	root := trialSetup(t, "h2b", true, "21")
	l := trialLabelsOf(t, root, "h2b")
	lp := trialFilePath(root, "h2b", "labels.tsv")
	lraw, _ := os.ReadFile(lp)
	var b strings.Builder
	for _, line := range strings.Split(string(lraw), "\n") {
		switch {
		case line == l.Singles[0]+"\tarm":
			line = l.Singles[0] + "\tpair"
		case line == l.Pair[0]+"\tpair":
			line = l.Pair[0] + "\tarm"
		}
		b.WriteString(line + "\n")
	}
	swapped := strings.TrimRight(b.String(), "\n") + "\n"
	trialWriteFile(t, lp, []byte(swapped))
	// 只改标签表：账里的哈希对不上，analyze 就拒
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 6, l.Labels[1]: 3, l.Labels[2]: 4}, 8)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "h2b", "--scores", sc); c == 0 || !strings.Contains(e, "labels.tsv 被改动") {
		t.Fatalf("改标签表应被账拒绝 code=%d err=%s", c, e)
	}
	// 连账一起重写：analyze 过得去，unblind 用钥匙拦下
	trialForgeLedger(t, root, "h2b", func(e *trialLedgerEntry) { trialSetKV(e, "labels_sha256", trialSHA([]byte(swapped))) })
	if _, e, c := trialRunT(t, root, "analyze", "--id", "h2b", "--scores", sc); c != 0 {
		t.Fatalf("最强攻击者伪造全套时 analyze 无从发现: %s", e)
	}
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "h2b")...); c == 0 || !strings.Contains(e, "角色") {
		t.Fatalf("角色与钥匙不符应拒绝揭盲 code=%d err=%s", c, e)
	}
}

// H5 与账本身：账被改一行、揭盲后改结论，verify 都能发现；手记的 ledger_head 能识破整本重写。
func TestTrialLedgerChainAndVerify(t *testing.T) {
	root, _, sc := trialAnalyzed(t, "lg", false)
	out, e, c := trialRunT(t, root, "analyze", "--id", "lg", "--scores", sc)
	if c != 0 {
		t.Fatal(e)
	}
	head := out[strings.Index(out, "ledger_head: ")+len("ledger_head: "):]
	head = strings.Fields(head)[0]
	if _, e, c := trialRunT(t, root, "unblind", "--id", "lg", "--ledger-head", "00"+head); c == 0 {
		t.Fatalf("手记账头不符应拒: %s", e)
	}
	if _, e, c := trialRunT(t, root, "unblind", "--id", "lg", "--ledger-head", head); c != 0 {
		t.Fatal(e)
	}
	if _, _, c := trialRunT(t, root, "verify", "--id", "lg"); c == 0 {
		t.Fatal("verify 不带 --ledger-head 必须拒")
	}
	if _, e, c := trialRunT(t, root, "verify", "--id", "lg", "--ledger-head", head); c != 0 {
		t.Fatalf("揭盲后 verify 应通过: %s", e)
	}
	cp := trialFilePath(root, "lg", trialConclusionFile)
	raw, _ := os.ReadFile(cp)
	trialWriteFile(t, cp, bytes.Replace(raw, []byte("p_value"), []byte("p_valuE"), 1))
	if _, _, c := trialRunT(t, root, "verify", "--id", "lg", "--ledger-head", head); c == 0 {
		t.Fatal("揭盲后改结论正文，verify 应发现（H5）")
	}
	trialWriteFile(t, cp, raw)
	// 账里改一行（不重算链）
	lp := trialFilePath(root, "lg", trialLedgerName)
	lr, _ := os.ReadFile(lp)
	trialWriteFile(t, lp, bytes.Replace(lr, []byte("perms=1000"), []byte("perms=9999"), 1))
	if _, e, c := trialRunT(t, root, "verify", "--id", "lg", "--ledger-head", head); c == 0 || !strings.Contains(e, "账被改动") {
		t.Fatalf("账被改一行应被哈希链发现 code=%d err=%s", c, e)
	}
	// 整本重写成另一本一致的账：靠手记的 ledger_head 识破
	trialWriteFile(t, lp, lr)
	trialForgeLedger(t, root, "lg", func(e *trialLedgerEntry) { trialSetKV(e, "perms", "9999") })
	if _, e, c := trialRunT(t, root, "verify", "--id", "lg", "--ledger-head", head); c == 0 {
		t.Fatalf("整本重写的账应被手记 ledger_head 识破: %s", e)
	}
	_ = fmt.Sprint
}
