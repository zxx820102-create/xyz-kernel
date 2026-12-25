package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

var testTZ = time.FixedZone("UTC+8", 8*3600)

const zeroSHA = "0000000000000000000000000000000000000000000000000000000000000000"

// datedVault 手工封四个卷，卷名里的时间是已知的：
// 11-05 一条、11-20 两条（同一卷）、11-30 17:00Z（北京时间 12-01 凌晨）一条、再加一个没有时间的旧卷。
func datedVault(t *testing.T) (dir string, key [32]byte, ids map[string]string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	key = [32]byte{7}
	ids = map[string]string{}
	seal1 := func(name string, texts ...string) {
		var rows []record
		for i, tx := range texts {
			r := makeRecord("text", zeroSHA, fmt.Sprint(name, i), "note", tx)
			ids[tx] = r["id"]
			rows = append(rows, r)
		}
		raw, err := encodeRows(rows)
		if err != nil {
			t.Fatal(err)
		}
		if err := seal(filepath.Join(dir, name), key, raw); err != nil {
			t.Fatal(err)
		}
	}
	seal1("vol-0001.xyze", "旧库里的番茄笔记，没有时间")
	seal1("vol-20261105T100000Z-aaaa0001.xyze", "十一月初：番茄种下去了")
	seal1("vol-20261120T100000Z-aaaa0002.xyze", "十一月下旬：番茄开花", "十一月下旬：另一条，讲湖边散步")
	seal1("vol-20261130T170000Z-aaaa0003.xyze", "跨月夜里：番茄结果了")
	return
}

func mcpToolsListJSON(t *testing.T) string {
	t.Helper()
	resp := handleMCPRequest(newMCPSession(), t.TempDir(), [32]byte{}, "", mcpRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"})
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func idsOf(res vaultSearchResult) []string {
	var out []string
	for _, m := range res.Matches {
		out = append(out, m.Text)
	}
	return out
}

func TestParseDateWindow(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, testTZ)
	lo, hi, err := parseDateWindow("2026-11-10", "2026-11-12", "", testTZ, now)
	if err != nil || !lo.Equal(time.Date(2026, 11, 10, 0, 0, 0, 0, testTZ)) || !hi.Equal(time.Date(2026, 11, 13, 0, 0, 0, 0, testTZ)) {
		t.Fatalf("--to is inclusive of that whole day: %v %v %v", lo, hi, err)
	}
	lo, hi, err = parseDateWindow("", "", "2026-02", testTZ, now)
	if err != nil || !lo.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, testTZ)) || !hi.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, testTZ)) {
		t.Fatalf("month: %v %v %v", lo, hi, err)
	}
	if lo, _, err = parseDateWindow("", "", "07", testTZ, now); err != nil || lo.Year() != 2026 || lo.Month() != 7 {
		t.Fatalf("bare month means this year: %v %v", lo, err)
	}
	lo, hi, err = parseDateWindow("2026-12-01", "", "", testTZ, now)
	if err != nil || hi.After(lo) == false && !hi.IsZero() {
		t.Fatalf("open end: %v %v %v", lo, hi, err)
	}
	if !hi.IsZero() {
		t.Fatalf("no --to means no upper bound, got %v", hi)
	}
	for _, bad := range [][3]string{{"2026-13-01", "", ""}, {"11-05", "", ""}, {"", "", "2026-1"}, {"", "", "13"}, {"2026-12-05", "2026-12-01", ""}, {"2026-11-01", "", "2026-11"}} {
		if _, _, err := parseDateWindow(bad[0], bad[1], bad[2], testTZ, now); err == nil {
			t.Fatalf("%v must be refused", bad)
		}
	}
	if lo, hi, err := parseDateWindow("", "", "", testTZ, now); err != nil || !lo.IsZero() || !hi.IsZero() {
		t.Fatalf("no window: %v %v %v", lo, hi, err)
	}
}

func TestWindowKeepsOnlyRecordsSealedInside(t *testing.T) {
	dir, key, _ := datedVault(t)
	lo, hi, _ := parseDateWindow("2026-11-10", "2026-11-25", "", time.UTC, time.Now())
	res, err := searchVaultContext(dir, key, searchOpts{Query: "番茄", Limit: 50, Context: 200, From: lo, To: hi})
	if err != nil || len(res.Matches) != 1 || !strings.Contains(res.Matches[0].Text, "开花") {
		t.Fatalf("%v %v", idsOf(res), err)
	}
	if res.Matches[0].Time != "2026-11-20T10:00:00Z" {
		t.Fatalf("time=%q", res.Matches[0].Time)
	}
	if res.Undated != 1 {
		t.Fatalf("the old undated tomato note must be counted as left out, undated=%d", res.Undated)
	}
}

// 具名回归：一天按本地算，不按 UTC。11-30 17:00Z 在北京时间已经是 12-01。
func TestDateWindowUsesLocalDayNotUTC(t *testing.T) {
	dir, key, _ := datedVault(t)
	for _, c := range []struct {
		loc  *time.Location
		want int
	}{{testTZ, 1}, {time.UTC, 0}} {
		lo, hi, err := parseDateWindow("2026-12-01", "2026-12-01", "", c.loc, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		res, err := searchVaultContext(dir, key, searchOpts{Query: "番茄", Context: 200, From: lo, To: hi})
		if err != nil || len(res.Matches) != c.want {
			t.Fatalf("%s: got %v %v want %d", c.loc, idsOf(res), err, c.want)
		}
	}
}

// 只给日期窗（没有词）：按时间顺序列；超过上限时说清共多少条。
func TestWindowOnlyListsInTimeOrderAndCountsAll(t *testing.T) {
	dir, key, _ := datedVault(t)
	lo, hi, _ := parseDateWindow("", "", "2026-11", time.UTC, time.Now())
	res, err := searchVaultContext(dir, key, searchOpts{Context: 200, From: lo, To: hi, Limit: 2})
	if err != nil || len(res.Matches) != 2 || res.Matched != 4 {
		t.Fatalf("%v matched=%d %v", idsOf(res), res.Matched, err)
	}
	if !strings.Contains(res.Matches[0].Text, "十一月初") || !strings.Contains(res.Matches[1].Text, "开花") {
		t.Fatalf("not oldest first: %v", idsOf(res))
	}
	if res.Undated != 1 {
		t.Fatalf("undated=%d", res.Undated)
	}
}

// 没有日期窗时，结果和旧的 searchVaultDir 一样（同样的条、同样的次序），只多了片段。
func TestNoWindowSameMatchesAsPlainSearch(t *testing.T) {
	dir, key, _ := datedVault(t)
	for _, q := range []string{"番茄", "湖边", "", "不存在的词"} {
		a, err := searchVaultDir(dir, key, q, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		b, err := searchVaultContext(dir, key, searchOpts{Query: q, Limit: 50, Context: 200})
		if err != nil || len(a.Matches) != len(b.Matches) {
			t.Fatalf("%q: %d vs %d %v", q, len(a.Matches), len(b.Matches), err)
		}
		for i := range a.Matches {
			if a.Matches[i].ID != b.Matches[i].ID || a.Matches[i].Text != b.Matches[i].Text {
				t.Fatalf("%q #%d differs", q, i)
			}
			if q != "" && q != "不存在的词" && len(b.Matches[i].Snippet) == 0 {
				t.Fatalf("%q #%d has no snippet", q, i)
			}
		}
	}
}

func TestAroundListsNeighboursByTime(t *testing.T) {
	dir, key, ids := datedVault(t)
	mid := ids["十一月下旬：番茄开花"]
	res, err := searchVaultContext(dir, key, searchOpts{Around: mid, K: 1, Context: 200})
	if err != nil || len(res.Matches) != 3 {
		t.Fatalf("%v %v", idsOf(res), err)
	}
	if !strings.Contains(res.Matches[0].Text, "十一月初") || !res.Matches[1].Self || !strings.Contains(res.Matches[2].Text, "湖边") {
		t.Fatalf("order/self wrong: %v", idsOf(res))
	}
	// 前缀（交接摘录里显示的 12 位）也认；唯一才认。
	res, err = searchVaultContext(dir, key, searchOpts{Around: mid[:12], K: 1, Context: 200})
	if err != nil || len(res.Matches) != 3 || !res.Matches[1].Self {
		t.Fatalf("prefix: %v %v", idsOf(res), err)
	}
	// 头一条：前面没有，不报错、不凑数。
	res, err = searchVaultContext(dir, key, searchOpts{Around: ids["旧库里的番茄笔记，没有时间"], K: 2, Context: 200})
	if err != nil || len(res.Matches) != 3 || !res.Matches[0].Self || res.Matches[0].Time != "" {
		t.Fatalf("edge: %v %v", idsOf(res), err)
	}
	for _, bad := range []string{"ffffffffffff", "abc", strings.Repeat("0", 64), ""} {
		if _, err := searchVaultContext(dir, key, searchOpts{Around: bad, K: 1}); bad != "" && err == nil {
			t.Fatalf("around %q must be refused", bad)
		}
	}
}

func TestAroundCapsK(t *testing.T) {
	dir, key, ids := datedVault(t)
	res, err := searchVaultContext(dir, key, searchOpts{Around: ids["十一月下旬：番茄开花"], K: 100000, Context: 50})
	if err != nil || len(res.Matches) != 5 {
		t.Fatalf("whole vault is 5 records: %v %v", idsOf(res), err)
	}
}

// 具名回归：旧库（alpha.2/3/4、main）照样能搜、能出片段、能按顺序看前后；被忘掉的那条哪条路都出不来。
func TestSearchContextWorksOnEveryOldVault(t *testing.T) {
	for _, name := range compatFixtures {
		t.Run(name, func(t *testing.T) {
			dir, key, _ := stageCompatFixture(t, name)
			res, err := searchVaultContext(dir, key, searchOpts{Query: "番茄", Limit: 10, Context: 8})
			if err != nil || len(res.Matches) != 1 {
				t.Fatalf("search: %v %v", res, err)
			}
			m := res.Matches[0]
			if h := spansHits(m.Snippet); len(h) != 1 || h[0] != "番茄" {
				t.Fatalf("hit not marked: %v", m.Snippet)
			}
			if _, dated := volumeTime(m.Volume); dated != (m.Time != "") {
				t.Fatalf("time %q vs volume %s", m.Time, m.Volume)
			}
			around, err := searchVaultContext(dir, key, searchOpts{Around: m.ID, K: 2, Context: 8})
			if err != nil || len(around.Matches) < 2 {
				t.Fatalf("around: %v %v", around, err)
			}
			selfs := 0
			for _, a := range around.Matches {
				if a.Self {
					selfs++
				}
			}
			if selfs != 1 {
				t.Fatalf("self marked %d times", selfs)
			}
			// 被忘掉的那条：词搜、日期窗、前后相邻，三条路都不许出现。
			wide, _, _ := parseDateWindow("2000-01-01", "2999-12-31", "", time.UTC, time.Now())
			all, err := searchVaultContext(dir, key, searchOpts{Query: compatForgetTag, Context: 50})
			win, err2 := searchVaultContext(dir, key, searchOpts{Context: 0, From: wide, Limit: 100})
			if err != nil || err2 != nil || len(all.Matches) != 0 {
				t.Fatalf("forgotten record by search: %v %v %v", all.Matches, err, err2)
			}
			for _, set := range [][]vaultSearchItem{win.Matches, around.Matches} {
				raw, _ := json.Marshal(set)
				if strings.Contains(string(raw), compatForgetTag) || strings.Contains(string(raw), compatForgotten) {
					t.Fatal("forgotten record came back through window/around")
				}
			}
		})
	}
}

// 具名回归：旧库没有时间——日期窗里如实说"有 N 条没时间、没列入"，不乱编一个时间。
func TestOldVaultWithoutTimeIsReportedNotGuessed(t *testing.T) {
	for _, name := range []string{"alpha2", "alpha3"} {
		dir, key, _ := stageCompatFixture(t, name)
		wide, _, _ := parseDateWindow("2000-01-01", "", "", time.UTC, time.Now())
		res, err := searchVaultContext(dir, key, searchOpts{From: wide, Context: 20, Limit: 100})
		if err != nil || len(res.Matches) != 0 || res.Undated == 0 || res.Undated != res.Total {
			t.Fatalf("%s: matches=%d undated=%d total=%d %v", name, len(res.Matches), res.Undated, res.Total, err)
		}
	}
}

// 具名回归：MCP 那条路的边界不变（每条只多带一个时间，见 mcp_search_test.go）——单次上限仍是主线的 10 条（不是搜索新加的 50/100）、空查询仍被拦、输出里没有片段标记，
// 工具说明里也没有新参数（日期窗、前后相邻只给命令行和 Studio）。
func TestMCPSearchStaysAsItWas(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	key := [32]byte{9}
	var rows []record
	for i := 0; i < 60; i++ {
		rows = append(rows, makeRecord("text", zeroSHA, fmt.Sprint(i), "note", fmt.Sprintf("第%d条 番茄 笔记", i)))
	}
	if _, _, _, err := ingestRecordsToDir(dir, key, rows, 100); err != nil {
		t.Fatal(err)
	}
	text := func(limit int, query string) string {
		resp := dispatchMCPToolCall(newMCPSession(), dir, key, "", 1, "xyz_memory_search", query, "", limit, "", "", "")
		raw, _ := json.Marshal(resp)
		return string(raw)
	}
	if out := text(999, "番茄"); !strings.Contains(out, "Found 10 match") || strings.Contains(out, "【") {
		t.Fatalf("limit 999: %.200s", out)
	}
	if out := text(0, ""); strings.Contains(out, "Found") || !strings.Contains(out, "搜索词太短") {
		t.Fatalf("empty query must stay refused: %.200s", out)
	}
	for _, bad := range []string{"around", "context", "\"from\"", "month"} {
		resp := mcpToolsListJSON(t)
		if strings.Contains(resp, bad) {
			t.Fatalf("MCP tool list grew a %q parameter", bad)
		}
	}
}
