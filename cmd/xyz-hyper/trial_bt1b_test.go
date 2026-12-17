package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BT1b：核验员发现——把 --private-file/--key-file 写成大写 TRIALS/t1/ 下、不带 .sealed 后缀，
// 在不分大小写的卷上其实落进 trials/t1/，旧的"只认后缀"放行。这里复现并要求现在被拒。

func trialRegisterOnly(t *testing.T, root, id string, extra ...string) (string, int) {
	t.Helper()
	sp := filepath.Join(root, id+".json")
	if err := os.WriteFile(sp, []byte(fmt.Sprintf(trialTestSpec, id, false)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, e, c := trialRunT(t, root, append([]string{"register", "--spec", sp}, extra...)...)
	return e, c
}

func TestTrialBT1bUpperCaseTrialsPathRefused(t *testing.T) {
	root := t.TempDir()
	if e, c := trialRegisterOnly(t, root, "t1"); c != 0 {
		t.Fatal(e)
	}
	bad := filepath.Join(root, "TRIALS", "t1", "key.dat") // 无 .sealed 后缀，大小写不同
	if _, e, c := trialRunT(t, root, "assign", "--id", "t1", "--seed", "1", "--key-file", bad); c == 0 || !strings.Contains(e, "trials/") {
		t.Fatalf("大写 TRIALS 下的 key-file 应被拒 code=%d err=%s", c, e)
	}
	if _, err := os.Stat(bad); err == nil {
		t.Fatal("被拒后钥匙不该已写出")
	}
	if e, c := trialRegisterOnly(t, root, "t2", "--private-file", filepath.Join(root, "Trials", "t2", "p.dat")); c == 0 || !strings.Contains(e, "trials/") {
		t.Fatalf("大小写混写的 private-file 应被拒 code=%d err=%s", c, e)
	}
	if _, e, c := trialRunT(t, root, "assign", "--id", "t1", "--seed", "1", "--private-file", filepath.Join(root, "TRIALS", "t1", "p.dat")); c == 0 {
		t.Fatalf("assign 的 private-file 指进 TRIALS 应被拒: %s", e)
	}
}

func TestTrialBT1bSymlinkIntoTrialsRefused(t *testing.T) {
	root := t.TempDir()
	if e, c := trialRegisterOnly(t, root, "t1"); c != 0 {
		t.Fatal(e)
	}
	link := filepath.Join(root, "elsewhere")
	if err := os.Symlink(filepath.Join(root, "trials"), link); err != nil {
		t.Skip("无法建符号链接:", err)
	}
	for _, p := range []string{filepath.Join(link, "t1", "k"), filepath.Join(link, "newdir", "k")} {
		if _, e, c := trialRunT(t, root, "assign", "--id", "t1", "--seed", "1", "--key-file", p); c == 0 || !strings.Contains(e, "trials/") {
			t.Fatalf("经符号链接落进 trials/ 应被拒（%s）code=%d err=%s", p, c, e)
		}
	}
	// 合法位置照常可用
	ok := filepath.Join(root, "dist-elsewhere", "t1", "key.dat")
	if _, e, c := trialRunT(t, root, "assign", "--id", "t1", "--seed", "1", "--key-file", ok); c != 0 {
		t.Fatalf("trials/ 之外的位置应可用: %s", e)
	}
}

func TestTrialBT1bAnalyzeWhitelistRejectsAnyExtraFile(t *testing.T) {
	for _, name := range []string{"notes.txt", "k.dat", "KEY", ".DS_Store", "scores.tsv", "spec.json.bak"} {
		root := trialSetup(t, "wl", false, "4")
		l := trialLabelsOf(t, root, "wl")
		sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 5}, 8)
		// 复现核验员的攻击：钥匙被放进试验目录，名字不带 .sealed
		kb, _ := os.ReadFile(trialDistributorPath(root, "wl", "key.sealed"))
		trialWriteFile(t, trialFilePath(root, "wl", name), kb)
		if _, e, c := trialRunT(t, root, "analyze", "--id", "wl", "--scores", sc); c == 0 || !strings.Contains(e, "未知文件") {
			t.Fatalf("试验目录里多出 %q 应拒绝 analyze code=%d err=%s", name, c, e)
		}
	}
	// blind/ 里多出东西、顶层是目录/符号链接，同样拒
	root := trialSetup(t, "wl2", false, "4")
	l := trialLabelsOf(t, root, "wl2")
	sc := trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 5}, 8)
	trialWriteFile(t, trialFilePath(root, "wl2", "blind/extra.dat"), []byte("x"))
	if _, e, c := trialRunT(t, root, "analyze", "--id", "wl2", "--scores", sc); c == 0 || !strings.Contains(e, "blind/extra.dat") {
		t.Fatalf("blind/ 里多出文件应拒 code=%d err=%s", c, e)
	}
	// 干净的目录照常放行
	root = trialSetup(t, "wl3", false, "4")
	l = trialLabelsOf(t, root, "wl3")
	sc = trialWriteScores(t, root, l.Labels, map[string]float64{l.Labels[0]: 5, l.Labels[1]: 5}, 8)
	if _, e, c := trialRunT(t, root, "analyze", "--id", "wl3", "--scores", sc); c != 0 {
		t.Fatalf("干净目录应可 analyze: %s", e)
	}
	if _, e, c := trialRunT(t, root, trialUnblindArgs(root, "wl3")...); c != 0 {
		t.Fatalf("干净目录应可揭盲: %s", e)
	}
}
