package chain

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func load(t *testing.T, b []byte) *Table {
	t.Helper()
	g, err := Load(b)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
func marshal(t *testing.T, x any) []byte {
	t.Helper()
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestChainGolden(t *testing.T) {
	g := load(t, fixture(t, "small.tsv"))
	r := g.Reach()
	var golden Report
	if err := json.Unmarshal(fixture(t, "small.golden"), &golden); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(marshal(t, r), marshal(t, golden)) {
		t.Fatal("synthetic reach changed")
	}
	if r.B.Regular.Num-r.A.Num != r.B.ViaPending || r.B.Regular.Num+r.B.Pending.Num != r.Legacy.Num || r.B.Regular.Den+r.B.Pending.Den != r.Legacy.Den {
		t.Fatal("layer accounting")
	}
	if r.B.ViaPending != 3 || r.B.Pending.Den != 3 || r.Overlap != 1 || r.Legacy.WishReach.Num != 2 {
		t.Fatal("pending or terminal reach")
	}
	edges, nodes := g.Tables()
	// Python json.dumps(ensure_ascii=False, separators=(",",":")) on synthetic evidence.
	if !bytes.Equal(nodes, fixture(t, "nodes.golden")) || digest(edges) != "95e30817ea6f8581bf921240487c533b58433ac8f351ebe60e328b72e420c667" {
		t.Fatal("projection drift")
	}
	var projection []byte
	for _, line := range bytes.Split(bytes.TrimSuffix(edges, []byte("\n")), []byte("\n")) {
		fields := bytes.Split(line, []byte("\t"))
		if len(fields) != 18 {
			t.Fatal("edge width")
		}
		projection = append(projection, bytes.Join(fields[:16], []byte("\t"))...)
		projection = append(projection, '\n')
	}
	if digest(projection) != r.ProjectionSHA || digest(bytes.TrimSpace(projection)) == r.ProjectionSHA {
		t.Fatal("projection must include final LF")
	}
}

func TestChainJSON(t *testing.T) {
	var b bytes.Buffer
	quote(&b, "中<>&/\"\\\b\f\n\r\t\x00\x1f\u2028\u2029")
	want := `"中<>&/\"\\\b\f\n\r\t\u0000\u001f` + "\u2028\u2029\""
	if b.String() != want || bytes.Equal(marshal(t, "中<>&/\"\\\b\f\n\r\t\x00\x1f\u2028\u2029"), b.Bytes()) {
		t.Fatalf("%q", b.String())
	}
}

func TestChainNormalization(t *testing.T) {
	for s, want := range map[string]string{
		"　Ａ\u00a0（原句\u2009是(注)）(编者注　：例) ": "A",
		"\x1c字\x1f(原文:句)":                 "字", "词(别名)": "词(别名)", "(原页称甲)": "(原页称甲)",
		"注(原句不应删)": "注(原句不应删)", "词(原页说甲))": "词(原页说甲))",
	} {
		if got := normalize(s); got != want {
			t.Errorf("%q got %q", s, got)
		}
	}
	for _, s := range []string{"許下", "現代的祈禱", "今天的愿", "prAYer", "WİSH", "人今天", "祝願"} {
		if !matches(s) {
			t.Errorf("missed %q", s)
		}
	}
	if matches("愿") || matches("今天") {
		t.Fatal("spurious match")
	}
}

func single(key, u, v string) string {
	return strings.Join([]string{"Z0", key, u, v, "x", "先后", "1", "", "", "", "原句直说", "", "撑", "", "收", "x"}, "\t") + "\n"
}
func base() string { return Header + "\n" + single("Z0-1", "a", "b") }

func TestChainInputAndGates(t *testing.T) {
	raw := base()
	for _, s := range []string{raw[:len(raw)-1], raw + "x\n", raw + "\xff\n", strings.Replace(raw, "seg", "id", 1), raw + single("Z0-1", "a", "c"), raw + single("", "a", "c"), raw + single("k", " ", "c"), strings.Replace(raw, "Z0-1", "x", 1), strings.ReplaceAll(raw, "\n", "\r\n")} {
		if _, err := Load([]byte(s)); err == nil {
			t.Errorf("accepted malformed %q", s)
		}
	}
	for token, line := range map[string]string{
		"新增环": single("k", "b", "a"), "全半角": single("k", "ｂ", "c"),
		"自环": single("k", "x", "x(原句:1)"), "单位": strings.Replace(single("k", "b", "c"), "\t1\t", "\t2e5 Ma\t", 1),
	} {
		if _, err := load(t, []byte(raw+line)).Check(nil, nil); err == nil || !strings.Contains(err.Error(), token) {
			t.Errorf("%s got %v", token, err)
		}
	}
	ok := raw + strings.Replace(single("k", "b", "c"), "\t1\t", "\t+2e5\t", 1)
	if _, err := load(t, []byte(ok)).Check(nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestChainReconcile(t *testing.T) {
	one, two := single("k1", "b", "c"), single("k2", "c", "d")
	old := load(t, []byte(base()+one+two))
	prev := marshal(t, old.Manifest())
	changed := strings.Replace(one, "原句直说", "假说", 1)
	cur := load(t, []byte(base()+changed))
	correct := Change{Key{"Z0", "k1"}, "更正", digest([]byte(one)), digest([]byte(changed)), "合成证据"}
	retract := Change{Key{"Z0", "k2"}, "撤回", digest([]byte(two)), "", "合成证据"}
	good := marshal(t, []Change{correct, retract})
	for _, x := range []*Table{cur, load(t, []byte(base()+changed+strings.Replace(two, "收", "撤", 1)))} {
		if _, err := x.Check(prev, good); err != nil {
			t.Fatal(err)
		}
	}
	bad := correct
	bad.Reason = "\x1f"
	wrong := correct
	wrong.Kind = "撤回"
	stale := correct
	stale.New = stale.Old
	for _, c := range [][]Change{{}, {correct}, {retract}, {correct, retract, retract}, {bad, retract}, {wrong, retract}, {stale, retract}} {
		if _, err := cur.Check(prev, marshal(t, c)); err == nil {
			t.Errorf("allowed %+v", c)
		}
	}
	for _, broken := range [][]byte{
		bytes.Replace(good, []byte(`"seg":"Z0",`), nil, 1),
		bytes.Replace(good, []byte(`"seg":"Z0"`), []byte(`"seg":"bad","seg":"Z0"`), 1),
		bytes.Replace(good, []byte(`"kind":"撤回"`), []byte(`"kind":"撤回","new":""`), 1),
	} {
		if _, err := cur.Check(prev, broken); err == nil {
			t.Fatal("malformed change record")
		}
	}
	if _, err := old.Check(prev, good); err == nil {
		t.Fatal("extra changes")
	}
	if _, err := cur.Check(nil, good); err == nil {
		t.Fatal("changes without prior")
	}
	if _, err := old.Check(prev, nil); err != nil {
		t.Fatal(err)
	}
	edit := bytes.Replace(prev, []byte("k2"), []byte("xx"), 1)
	for _, p := range [][]byte{edit, {}, []byte("null"), append(prev, '1')} {
		if _, err := cur.Check(p, good); err == nil {
			t.Fatal("broken previous manifest")
		}
	}
}

func TestChainControl(t *testing.T) {
	x := single("Z0-2", "b", "c")
	r := load(t, []byte(base()+x+single("parallel", "b", "c"))).Reach()
	if r.B.Cuts[1].Status != "非割边" || r.B.Cuts[1].LostNodes != 0 {
		t.Fatal(r.B.Cuts)
	}
	r = load(t, []byte(base()+strings.Replace(x, "原句直说", "候选", 1))).Reach()
	if r.A.Cuts[1].Status != "A 排除待核" || r.B.Cuts[1].After != 1 {
		t.Fatal(r.A.Cuts)
	}
	r = load(t, []byte(strings.Replace(base(), "原句直说", "候选", 1))).Reach()
	if r.A.Pct != "无数据" || r.A.WeakComponents != 0 || r.A.Cuts[0].Status != "缺边" {
		t.Fatal(r.A)
	}
}

func dated(key, u, v, age string) string {
	return strings.Replace(single(key, u, v), "\t1\t", "\t"+age+"\t", 1)
}

// A2CHAIN-2a: a new edge must not run against the time already on the chain.
// Synthetic copy of the K-Pg (66 Ma) edge glued onto a 443 Ma step.
func TestChainTimeDirection(t *testing.T) {
	prefix := base() + dated("silurian", "b", "c", "443")
	prev := marshal(t, load(t, []byte(prefix)).Manifest())
	for name, line := range map[string]string{
		"next step older (K-Pg onto Silurian)": dated("kpg", "x", "b", "66"),
		"previous step younger":                dated("late", "c", "d", "5000"),
		"previous step younger (root edge)":    dated("early", "b", "e", "5000"),
	} {
		cur := load(t, []byte(prefix+line))
		if _, err := cur.Check(nil, nil); err == nil || !strings.Contains(err.Error(), "时间倒流") {
			t.Errorf("%s: full audit got %v", name, err)
		}
		if _, err := cur.Check(prev, nil); err == nil || !strings.Contains(err.Error(), "时间倒流") {
			t.Errorf("%s: incremental got %v", name, err)
		}
	}
	// Forward in time, equal, or inside the 50% + 1 Ma tolerance: allowed.
	for _, line := range []string{dated("fwd", "x", "b", "500"), dated("eq", "x", "b", "443"), dated("tol", "x", "b", "300"), dated("small", "c", "d", "0.5")} {
		if _, err := load(t, []byte(prefix+line)).Check(prev, nil); err != nil {
			t.Errorf("rejected %q: %v", line, err)
		}
	}
}

// A new edge with no readable year is neither passed nor blocked, but it is counted.
func TestChainTimeDirectionUndated(t *testing.T) {
	prefix := base() + dated("silurian", "b", "c", "443")
	prev := marshal(t, load(t, []byte(prefix)).Manifest())
	cur := load(t, []byte(prefix+dated("none", "x", "b", "—")+dated("none2", "y", "b", "约 66")))
	_, undated, err := cur.CheckDetail(prev, nil)
	if err != nil || undated != 2 {
		t.Fatalf("undated=%d err=%v", undated, err)
	}
}

func (t *Table) Check(previous, changes []byte) (Manifest, error) {
	m, _, err := t.CheckDetail(previous, changes)
	return m, err
}
