package kernel

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"unicode"
)

// chain_sample.tsv 是 138 亿年链（冻结副本 sha256 d5e6be48…c2fd3，3418 行）的确定性子集：
// 每隔 11 行取 1 行（行号 %11==0），再强制带上三条"许愿"行（CZ-2-2、CZ-2-3、CZ-2-5）、
// 端点含 " < > & 的行、端点最长的行。只留 key、from、to、what 四列。
// 这是 TT-11 的反例语料：真实中文，而不是合成的 memory-record-N。
const chainSamplePath = "testdata/chain_sample.tsv"

type chainRow struct{ key, from, to, what string }

func loadChainSample(tb testing.TB) []chainRow {
	tb.Helper()
	f, err := os.Open(chainSamplePath)
	if err != nil {
		tb.Fatalf("open %s: %v", chainSamplePath, err)
	}
	defer f.Close()
	var rows []chainRow
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		p := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
		if len(p) != 4 {
			tb.Fatalf("bad row (%d cols): %q", len(p), sc.Text())
		}
		rows = append(rows, chainRow{p[0], p[1], p[2], p[3]})
	}
	if err := sc.Err(); err != nil {
		tb.Fatal(err)
	}
	return rows
}

func (r chainRow) doc() string { return r.from + " " + r.to + " " + r.what }

func chainSampleIndex(tb testing.TB) (*FastInvertedIndex, []chainRow) {
	rows := loadChainSample(tb)
	idx := NewFastInvertedIndex(len(rows))
	for _, r := range rows {
		idx.AddDoc(r.doc())
	}
	return idx, rows
}

func u32Equal(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func hasSpace(s string) bool { return strings.IndexFunc(s, unicode.IsSpace) >= 0 }

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// 所有不含空白的端点名（from/to/what）。
func chainQueries(rows []chainRow) []string {
	seen := map[string]struct{}{}
	var qs []string
	for _, r := range rows {
		for _, s := range []string{r.from, r.to, r.what} {
			if s == "" || hasSpace(s) {
				continue
			}
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			qs = append(qs, s)
		}
	}
	return qs
}

// 差分：每个端点名的 O(1) 结果必须与线性扫描完全一致。
func TestFastIndexChainEndpointsMatchLinear(t *testing.T) {
	idx, rows := chainSampleIndex(t)
	qs := chainQueries(rows)
	if len(qs) < 300 {
		t.Fatalf("语料太小：只有 %d 个查询", len(qs))
	}
	mismatch, zero, cjk := 0, 0, 0
	for _, q := range qs {
		if !isASCII(q) {
			cjk++
		}
		lin := LinearScanBaseline(idx.docs, q)
		got := idx.QueryO1(q)
		if !u32Equal(lin, got) {
			mismatch++
			if len(got) == 0 {
				zero++
			}
			if mismatch <= 8 {
				t.Errorf("不一致 %q：O(1) %d 条，线性 %d 条", q, len(got), len(lin))
			}
		}
	}
	t.Logf("查询 %d 个（非 ASCII %d）；O(1) 与线性不一致 %d 个（其中 O(1) 一条没找到 %d 个）", len(qs), cjk, mismatch, zero)
	if mismatch != 0 {
		t.Fatalf("O(1) 与线性扫描不一致的查询数 = %d，应为 0", mismatch)
	}
}

// "许愿"是验收词：线性扫描 3 条（CZ-2-2、CZ-2-3、CZ-2-5），O(1) 必须同样 3 条。
func TestFastIndexXuYuan(t *testing.T) {
	idx, _ := chainSampleIndex(t)
	lin := LinearScanBaseline(idx.docs, "许愿")
	got := idx.QueryO1("许愿")
	t.Logf("许愿：线性 %d 条，O(1) %d 条", len(lin), len(got))
	if len(lin) != 3 {
		t.Fatalf("子集里'许愿'应有 3 条线性命中，实际 %d", len(lin))
	}
	if !u32Equal(lin, got) {
		t.Fatalf("许愿：O(1)=%v 线性=%v", got, lin)
	}
}

// 子串、跨空白、单字、中英夹杂：只要含非 ASCII，O(1) 必须与线性逐条相同。
func TestFastIndexSubstringAndSpanQueriesMatchLinear(t *testing.T) {
	idx, rows := chainSampleIndex(t)
	var qs []string
	for _, name := range chainQueries(rows) {
		rs := []rune(name)
		for n := 1; n <= 3; n++ {
			for i := 0; i+n <= len(rs); i += 3 + n {
				qs = append(qs, string(rs[i:i+n]))
			}
		}
	}
	for _, r := range rows { // 跨空白：整句、from+空格+to
		qs = append(qs, r.from+" "+r.to, r.doc())
	}
	qs = append(qs, "煤", "光", "，", "（", "10⁻¹²", "ΛCDM", "Planck 时期", "不存在的词语序列")
	bad, total := 0, 0
	for _, q := range qs {
		if q == "" || isASCII(q) {
			continue
		}
		total++
		lin := LinearScanBaseline(idx.docs, q)
		got := idx.QueryO1(q)
		if !u32Equal(lin, got) {
			bad++
			if bad <= 8 {
				t.Errorf("不一致 %q：O(1) %d 条，线性 %d 条", q, len(got), len(lin))
			}
		}
	}
	t.Logf("子串/跨空白查询 %d 个，不一致 %d 个", total, bad)
	if bad != 0 {
		t.Fatalf("不一致 %d / %d", bad, total)
	}
}

// ASCII 行为不变：整词仍然 O(1) 命中，ASCII 子串仍不命中。
func TestFastIndexASCIIBehaviourUnchanged(t *testing.T) {
	idx := NewFastInvertedIndex(4)
	idx.AddDoc("Cosmic Needle 42")
	idx.AddDoc("needles are small")
	idx.AddDoc("cosmic-needle needle")
	if got := idx.QueryO1("NEEDLE"); !u32Equal(got, []uint32{0, 2}) {
		t.Fatalf("整词应命中 0、2，实际 %v", got)
	}
	if got := idx.QueryO1("need"); len(got) != 0 {
		t.Fatalf("ASCII 子串不应被 O(1) 命中（行为不变），实际 %v", got)
	}
	if got := idx.QueryO1("absent"); len(got) != 0 {
		t.Fatalf("absent: %v", got)
	}
}

// 中英夹杂文档里，ASCII 查询仍只按整段 ASCII 命中，不会按子串命中；纯 ASCII 文档语义不变。
func TestFastIndexMixedDocASCIIQueryStaysWholeToken(t *testing.T) {
	idx := NewFastInvertedIndex(4)
	idx.AddDoc("abc时期")
	idx.AddDoc("DNA复制 与 abc")
	if got := idx.QueryO1("ab"); len(got) != 0 {
		t.Fatalf("ASCII 子串 ab 不应命中，实际 %v", got)
	}
	if got := idx.QueryO1("bc"); len(got) != 0 {
		t.Fatalf("ASCII 子串 bc 不应命中，实际 %v", got)
	}
	if got := idx.QueryO1("abc"); !u32Equal(got, []uint32{0, 1}) {
		t.Fatalf("整段 ASCII abc 应命中 0、1，实际 %v", got)
	}
	if got := idx.QueryO1("dna"); !u32Equal(got, []uint32{1}) {
		t.Fatalf("DNA 应命中 1，实际 %v", got)
	}
	if got := idx.QueryO1("c时"); !u32Equal(got, []uint32{0}) {
		t.Fatalf("含非 ASCII 的查询按子串命中，应得 0，实际 %v", got)
	}
}
