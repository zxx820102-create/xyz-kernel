package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func writeLedger(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWallPulseLineUnsetIsNotConnectedNotZero(t *testing.T) {
	t.Setenv(receiptsRootEnv, "")
	if got := wallPulseLine(); got != "还在等的愿：未接入" {
		t.Fatalf("未设置必须显示未接入，得 %q", got)
	}
	t.Setenv(receiptsRootEnv, filepath.Join(t.TempDir(), "不存在"))
	if got := wallPulseLine(); got != "还在等的愿：未接入" {
		t.Fatalf("路径不存在也是未接入，得 %q", got)
	}
}

func TestWallPulseLineFromDirWithSentLedger(t *testing.T) {
	dir := t.TempDir()
	old := strconv.FormatInt(time.Now().Add(-48*time.Hour).UnixMilli(), 10)
	fresh := strconv.FormatInt(time.Now().Add(-1*time.Hour).UnixMilli(), 10)
	// 手算：d1 无心且过 24h → 等；d2 只有 XYZ 的 1 颗 → 等；d3 过 24h 有真人心 → 不等；d4 才 1 小时 → 不等。
	body := "ddddddddddd1\t" + old + "\t0\n" +
		"ddddddddddd2\t" + old + "\t1\n" +
		"ddddddddddd3\t" + old + "\t2\n" +
		"ddddddddddd4\t" + fresh + "\t0\n"
	writeLedger(t, dir, receiptsLedgerName, body)
	writeLedger(t, dir, receiptsSentName, "id\t时刻\t心status\nddddddddddd2\t1\t200\nddddddddddd3\t1\t200\n")
	t.Setenv(receiptsRootEnv, dir)
	if got := wallPulseLine(); got != "还在等的愿：2" {
		t.Fatalf("期望 2，得 %q", got)
	}
}

func TestWallPulseCLIOutputOnSample(t *testing.T) {
	wp, err := loadWallPulse(filepath.Join("..", "..", "kernel", "testdata", "caught-sample.tsv"),
		filepath.Join("..", "..", "kernel", "testdata", "caught-sample-xyzsent.tsv"), 1700100000000)
	if err != nil {
		t.Fatal(err)
	}
	want := "还在等的愿：6（共 9 颗有效，坏行 3；其中只有 XYZ 的心 2、一颗都没有 4；满 24 小时按严格大于算）\n"
	if got := formatWallPulse(wp); got != want {
		t.Fatalf("得 %q 要 %q", got, want)
	}
}

func TestHealPageShowsWaitingLineAndAPI(t *testing.T) {
	srv, err := NewHealingPortalServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.sea.Close()
	h := srv.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), "还在等的愿") || !strings.Contains(rec.Body.String(), "/api/wall-pulse") {
		t.Fatal("heal 页缺少 还在等的愿 一行")
	}
	t.Setenv(receiptsRootEnv, "")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/wall-pulse", nil))
	if !strings.Contains(rec.Body.String(), "未接入") {
		t.Fatalf("未设置环境变量时 API 应报未接入：%s", rec.Body.String())
	}
}
