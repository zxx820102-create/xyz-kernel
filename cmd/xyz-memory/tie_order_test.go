package main

import (
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const tieQuery = "alpha beta gamma delta epsilon zeta eta theta iota kappa"
const tieText = "kappa iota theta eta zeta epsilon delta gamma beta alpha — 同一句话，只有 ID 不同"

// tieVault: 24 条正文完全相同、只有 ID 不同的记录，分在 4 个有时间的卷（各 5 条）和 1 个没有时间的旧卷（4 条）。
// 再放几条不相干的记录，让词频统计有意义。返回每条记录的 ID 与所在卷名。
func tieVault(t *testing.T) (dir string, key [32]byte, volOf map[string]string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	key = [32]byte{9}
	volOf = map[string]string{}
	seal1 := func(name string, n int, text string, track bool) {
		var rows []record
		for i := 0; i < n; i++ {
			r := makeRecord("text", zeroSHA, fmt.Sprint(name, "#", i), "note", text)
			if track {
				volOf[r["id"]] = name
			}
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
	seal1("vol-0001.xyze", 4, tieText, true)
	seal1("vol-20261101T100000Z-bbbb0001.xyze", 5, tieText, true)
	seal1("vol-20261115T100000Z-bbbb0002.xyze", 5, tieText, true)
	seal1("vol-20261130T170000Z-bbbb0003.xyze", 5, tieText, true)
	seal1("vol-20261210T080000Z-bbbb0004.xyze", 5, tieText, true)
	seal1("vol-20261211T080000Z-bbbb0005.xyze", 3, "alpha 只出现一个词的闲话", false)
	seal1("vol-20261212T080000Z-bbbb0006.xyze", 3, "gamma delta 另外几句闲话", false)
	return
}

// wantTieOrder: 同分按时间新→旧（没有时间的旧卷排最后），再按 ID 升序。
func wantTieOrder(volOf map[string]string) []string {
	ids := make([]string, 0, len(volOf))
	for id := range volOf {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		ti, oki := volumeTime(volOf[ids[i]])
		tj, okj := volumeTime(volOf[ids[j]])
		if oki != okj {
			return oki
		}
		if oki && !ti.Equal(tj) {
			return ti.After(tj)
		}
		return ids[i] < ids[j]
	})
	return ids
}

func matchIDs(res vaultSearchResult) []string {
	out := []string{}
	for _, m := range res.Matches {
		out = append(out, m.ID)
	}
	return out
}

// CLI/Studio 走 searchVaultContext，MCP 走 searchVaultDir：同一个查询跑 20 次，次序必须逐位相同且符合约定。
func TestSearchTieOrderStableAcrossEntrances(t *testing.T) {
	dir, key, volOf := tieVault(t)
	want := wantTieOrder(volOf)
	for run := 0; run < 20; run++ {
		a, err := searchVaultContext(dir, key, searchOpts{Query: tieQuery, Limit: 100, Context: 50})
		if err != nil {
			t.Fatal(err)
		}
		b, err := searchVaultDir(dir, key, tieQuery, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		ga := matchIDs(a)
		if len(ga) < len(want) || !reflect.DeepEqual(ga[:len(want)], want) {
			t.Fatalf("run %d: searchVaultContext 同分次序不对\n got %v\nwant %v", run, ga, want)
		}
		if gb := matchIDs(b); len(gb) < len(want) || !reflect.DeepEqual(gb[:len(want)], want) {
			t.Fatalf("run %d: searchVaultDir 同分次序不对\n got %v\nwant %v", run, gb, want)
		}
	}
}

// 分数本身要逐位确定：同一条记录反复算、正文相同的记录之间，浮点位都必须一样。
func TestScoreBM25BitwiseDeterministic(t *testing.T) {
	dir, key, volOf := tieVault(t)
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	qToks := tokenizeLocal(tieQuery)
	expQ := expandConceptTokens(qToks)
	var first uint64
	for id := range volOf {
		for run := 0; run < 30; run++ {
			sc := scoreBM25Record(tieQuery, qToks, expQ, id, snap.byID[id]["text"], snap)
			if sc <= 0 || sc == 2.0 {
				t.Fatalf("score %v: 本测试要走 BM25 累加分支", sc)
			}
			if first == 0 {
				first = math.Float64bits(sc)
			}
			if math.Float64bits(sc) != first {
				t.Fatalf("同样的正文、同样的查询，分数位不同：%x vs %x", math.Float64bits(sc), first)
			}
		}
	}
}
