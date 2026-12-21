package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// edgeVault 封四个卷，时间正好卡在北京时间 12-01 这一天的两头：
// A 11-30T15:59:59Z（北京 11-30 23:59:59，差一秒不算）、B 11-30T16:00:00Z（北京 12-01 00:00:00，正好是下界，要列入）、
// C 12-01T15:59:59Z（北京 12-01 23:59:59，最后一秒，要列入）、D 12-01T16:00:00Z（北京 12-02 00:00:00，正好是上界，不列入）。
func edgeVault(t *testing.T) (dir string, key [32]byte) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	key = [32]byte{9}
	for i, c := range []struct{ vol, text string }{
		{"vol-20261130T155959Z-eeee0001.xyze", "边界A：差一秒"},
		{"vol-20261130T160000Z-eeee0002.xyze", "边界B：下界当刻"},
		{"vol-20261201T155959Z-eeee0003.xyze", "边界C：最后一秒"},
		{"vol-20261201T160000Z-eeee0004.xyze", "边界D：上界当刻"},
	} {
		raw, err := encodeRows([]record{makeRecord("text", zeroSHA, fmt.Sprint("edge", i), "note", c.text)})
		if err != nil {
			t.Fatal(err)
		}
		if err := seal(filepath.Join(dir, c.vol), key, raw); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func edgeTags(s string) string {
	var got []string
	for _, tag := range []string{"边界A", "边界B", "边界C", "边界D"} {
		if strings.Contains(s, tag) {
			got = append(got, tag[len("边界"):])
		}
	}
	return strings.Join(got, "")
}

// 具名回归：日期窗的两头。下界那一刻（北京 12-01 00:00:00）要列入，上界那一刻（北京 12-02 00:00:00）不列入，
// 差一秒也不越界。--to 含当天，所以上界是 --to 的次日零点（不含）。
func TestDateWindowBoundaryInstants(t *testing.T) {
	dir, key := edgeVault(t)
	lo, hi, err := parseDateWindow("2026-12-01", "2026-12-01", "", testTZ, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	res, err := searchVaultContext(dir, key, searchOpts{Query: "边界", Limit: 50, Context: 200, From: lo, To: hi})
	if err != nil || edgeTags(strings.Join(idsOf(res), " ")) != "BC" {
		t.Fatalf("12-01 (UTC+8) must hold exactly B and C, got %q %v", edgeTags(strings.Join(idsOf(res), " ")), err)
	}
	mlo, mhi, err := parseDateWindow("", "", "2026-12", testTZ, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	res, err = searchVaultContext(dir, key, searchOpts{Query: "边界", Limit: 50, Context: 200, From: mlo, To: mhi})
	if err != nil || edgeTags(strings.Join(idsOf(res), " ")) != "BCD" {
		t.Fatalf("December (UTC+8) must hold B, C, D but not A, got %q %v", edgeTags(strings.Join(idsOf(res), " ")), err)
	}
}

// 子进程入口：不设 searchLoc，用进程自己的本机时区（TZ=Asia/Shanghai）走真的命令和 Studio 接口。
func TestSearchLocalClockHelper(t *testing.T) {
	dir := os.Getenv("XYZ_EDGE_DIR")
	if dir == "" {
		t.Skip("only runs as a child of TestSearchDefaultsToLocalClock")
	}
	if _, off := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local).Zone(); off != 8*3600 {
		t.Fatalf("child clock is not UTC+8: %d", off)
	}
	kp := os.Getenv("XYZ_EDGE_KEY")
	var out bytes.Buffer
	if err := run([]string{"search", "--from", "2026-12-01", "--to", "2026-12-01", "--key", kp, "--dir", dir}, strings.NewReader(""), &out, false, true); err != nil {
		t.Fatal(err)
	}
	if got := edgeTags(out.String()); got != "BC" {
		t.Fatalf("command on the local clock: %q\n%s", got, out.String())
	}
	keyRaw, err := os.ReadFile(kp)
	if err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	copy(key[:], keyRaw)
	const tok = "edge-clock-test-token-1234567890"
	h := newStudioHandler(dir, key, tok)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, studioTestRequest(http.MethodGet, "/?token="+tok, nil))
	cks := r.Result().Cookies()
	if len(cks) == 0 {
		t.Fatal("no session cookie")
	}
	req := studioTestRequest(http.MethodGet, "/api/search?from=2026-12-01&to=2026-12-01", nil)
	req.AddCookie(cks[0])
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || edgeTags(rec.Body.String()) != "BC" {
		t.Fatalf("Studio on the local clock: %d %q", rec.Code, edgeTags(rec.Body.String()))
	}
}

// 具名回归：命令和 Studio 默认按本机时区算"一天"（不是 UTC、也不要求测试手动改 searchLoc）。
// 起一个 TZ=Asia/Shanghai 的子进程，只信它自己的默认时钟。
func TestSearchDefaultsToLocalClock(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows 上 Go 的 time.Local 取自系统时区设置，不读 TZ 环境变量，子进程没法这样切时区；
		// 日期窗口按时区切天的逻辑仍由同文件里显式传时区的用例在三个平台上覆盖。
		t.Skip("TZ env does not set time.Local on Windows")
	}
	if _, err := time.LoadLocation("Asia/Shanghai"); err != nil {
		t.Skip("no tz database on this machine")
	}
	dir, key := edgeVault(t)
	kp := writeKeyFile(t, filepath.Dir(dir), key)
	cmd := exec.Command(os.Args[0], "-test.run=^TestSearchLocalClockHelper$", "-test.v")
	cmd.Env = append(os.Environ(), "TZ=Asia/Shanghai", "XYZ_EDGE_DIR="+dir, "XYZ_EDGE_KEY="+kp)
	b, err := cmd.CombinedOutput()
	if err != nil || strings.Contains(string(b), "--- SKIP") {
		t.Fatalf("child: %v\n%s", err, b)
	}
}
