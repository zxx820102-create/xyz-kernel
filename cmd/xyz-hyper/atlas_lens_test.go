package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// lensRepo 在临时目录里按 rel→内容 铺一个虚构仓库，只用于测试。
func lensRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func lensTargets(t *testing.T, root string) []string {
	t.Helper()
	st := scanEvolutionLens(root)
	if len(st.Assets) != 1 {
		t.Fatalf("want 1 asset, got %+v", st.Assets)
	}
	return st.Assets[0].Targets
}

func TestScanEvolutionLensLinksRealAssets(t *testing.T) {
	root := t.TempDir()
	mustMkdir := func(rel string) {
		if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	mustMkdir("kernel")
	mustMkdir("examples/cartridges")
	mustMkdir("docs/adr")

	mustWrite("kernel/merkle_guard.go", "package kernel\n\nfunc MerkleCheck() {}\n")
	mustWrite("kernel/portable_capsule.go", "package kernel\n\nfunc PackCapsule() {}\n")
	mustWrite("examples/cartridges/sample.tsv", "seg\tfrom\tto\nZ0\t香农\t默克尔树与胶囊\nZ0\tA\tB\n")
	mustWrite("docs/adr/0001-capsule.md", "# ADR-0001 Universal Capsule\nUses portable_capsule.go and merkle.\n")
	mustWrite("docs/GOOD-FIRST-TASKS.md", "# Good First Tasks\n\n## Add a 3-line experience card\n### Fix one typo\n")

	st := scanEvolutionLens(root)
	if st.CartridgeCount != 1 || st.CartridgeRows != 2 {
		t.Fatalf("unexpected cartridge stats: %+v", st)
	}
	if st.ADRCount != 1 {
		t.Fatalf("expected 1 ADR, got %d", st.ADRCount)
	}
	if len(st.OpenTaskHints) != 2 {
		t.Fatalf("expected 2 task hints, got %+v", st.OpenTaskHints)
	}
	if len(st.Assets) != 2 {
		t.Fatalf("expected 2 assets, got %+v", st.Assets)
	}
	foundLink := false
	for _, a := range st.Assets {
		if len(a.Targets) > 0 {
			foundLink = true
		}
	}
	if !foundLink {
		t.Fatalf("expected at least one real kernel target link in %+v", st.Assets)
	}
}

func TestEvolutionLensHTTPRoute(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "kernel"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "kernel", "wish_core.go"), []byte("package kernel\n"), 0o600)

	mux := http.NewServeMux()
	registerEvolutionLensRoutes(mux, root)

	req := httptest.NewRequest(http.MethodGet, "/api/lens", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var got evolutionLoopState
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
}

// 刚好落在线上：stem 6 个字符算连线，5 个不算。
func TestLensStemLengthBoundary(t *testing.T) {
	root := lensRepo(t, map[string]string{
		"kernel/abcdef.go":          "package kernel\n",
		"kernel/abcde.go":           "package kernel\n",
		"examples/cartridges/a.tsv": "h\nabcdef abcde\n",
	})
	if got := lensTargets(t, root); !reflect.DeepEqual(got, []string{"abcdef.go"}) {
		t.Fatalf("got %v", got)
	}
}

// 8 个内核文件都被点名，只连前 6 个。
func TestLensTargetCapIsSix(t *testing.T) {
	files := map[string]string{}
	var names []string
	for i := 1; i <= 8; i++ {
		n := fmt.Sprintf("part%d.go", i)
		files["kernel/"+n] = "package kernel\n"
		names = append(names, n)
	}
	files["examples/cartridges/a.tsv"] = "h\n" + strings.Join(names, " ") + "\n"
	got := lensTargets(t, lensRepo(t, files))
	if !reflect.DeepEqual(got, names[:6]) {
		t.Fatalf("got %v", got)
	}
}

func TestLensTaskHintCapIsFour(t *testing.T) {
	root := lensRepo(t, map[string]string{
		"kernel/a.go":              "package kernel\n",
		"docs/GOOD-FIRST-TASKS.md": "# T\n## 1\n## 2\n### 3\n## 4\n## 5\n## 6\n",
	})
	if got := scanEvolutionLens(root).OpenTaskHints; !reflect.DeepEqual(got, []string{"1", "2", "3", "4"}) {
		t.Fatalf("got %v", got)
	}
}

// 表头、注释、空行不计；只认 .tsv；子目录里的也算。
func TestLensCartridgeCounting(t *testing.T) {
	root := lensRepo(t, map[string]string{
		"kernel/a.go":                   "package kernel\n",
		"examples/cartridges/a.tsv":     "# 注释\nhead\n\nr1\n# 又一条注释\nr2\n",
		"examples/cartridges/sub/b.tsv": "head\nr1\n",
		"examples/cartridges/notes.txt": "head\nr1\nr2\nr3\n",
		"examples/cartridges/c.tsv.bak": "head\nr1\n",
	})
	st := scanEvolutionLens(root)
	if st.CartridgeCount != 2 || st.CartridgeRows != 3 {
		t.Fatalf("count=%d rows=%d", st.CartridgeCount, st.CartridgeRows)
	}
}

// 8 条关键词规则逐词各一条，期望写死（不从 lensKeywordRules 里取，免得规则被清空时测试也跟着空）。
func TestLensKeywordRulesEachHit(t *testing.T) {
	if len(lensKeywordRules) != 8 {
		t.Fatalf("rules=%d，改了规则要同步改本测试", len(lensKeywordRules))
	}
	cases := []struct{ word, stem string }{
		{"merkle", "merkle"}, {"默克尔", "merkle"}, {"gf256", "reed"}, {"里德所罗门", "reed"},
		{"xyz-v2", "capsule"}, {"胶囊", "capsule"}, {"consensus", "nervous"}, {"calm", "nervous"},
		{"授权", "consent"}, {"星愿", "wish"}, {"疗愈", "wish"}, {"演化", "dna"}, {"pareto", "dna"},
		{"wal", "store"}, {"mmap", "store"}, {"分卷", "store"},
	}
	for _, c := range cases {
		file := "zz" + c.stem + ".go"
		root := lensRepo(t, map[string]string{
			"kernel/" + file:            "package kernel\n",
			"examples/cartridges/a.tsv": "h\n" + c.word + "\n",
		})
		if got := lensTargets(t, root); !reflect.DeepEqual(got, []string{file}) {
			t.Errorf("%q → %v，想要 %s", c.word, got, file)
		}
	}
	root := lensRepo(t, map[string]string{
		"kernel/zzmerkle.go":        "package kernel\n",
		"examples/cartridges/a.tsv": "h\n无关的话\n",
	})
	if got := lensTargets(t, root); len(got) != 0 {
		t.Fatalf("没有关键词却连了 %v", got)
	}
}

func TestLensHotspotsAndScanned(t *testing.T) {
	var b strings.Builder
	b.WriteString("package kernel\n\nfunc hot(x int) int {\n")
	for i := 0; i < 17; i++ {
		fmt.Fprintf(&b, "\tif x == %d {\n\t\tx++\n\t}\n", i)
	}
	b.WriteString("\treturn x\n}\n")
	hot := scanEvolutionLens(lensRepo(t, map[string]string{"kernel/hot.go": b.String()}))
	if !hot.Scanned || hot.Hotspots != 1 {
		t.Fatalf("hot: %+v", hot)
	}
	calm := scanEvolutionLens(lensRepo(t, map[string]string{"kernel/ok.go": "package kernel\n\nfunc ok() {}\n"}))
	if !calm.Scanned || calm.Hotspots != 0 {
		t.Fatalf("calm: %+v", calm)
	}
}

// 没找到 kernel/：说没读到，不说健康。
func TestLensNotARepoIsNotScanned(t *testing.T) {
	mux := http.NewServeMux()
	registerEvolutionLensRoutes(mux, t.TempDir())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/lens", nil))
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["scanned"] != false || got["hotspots"] != float64(0) {
		t.Fatalf("got %v", got)
	}
}

func TestLensCacheTTL(t *testing.T) {
	root := lensRepo(t, map[string]string{"kernel/a.go": "package kernel\n", "examples/cartridges/a.tsv": "h\nr\n"})
	c := &lensCache{ttl: time.Hour}
	if c.get(root).CartridgeRows != 1 {
		t.Fatal("first scan")
	}
	_ = os.WriteFile(filepath.Join(root, "examples/cartridges/a.tsv"), []byte("h\nr\nr\n"), 0o600)
	if c.get(root).CartridgeRows != 1 {
		t.Fatal("ttl 内应返回缓存")
	}
	c.ttl = 0
	if c.get(root).CartridgeRows != 2 {
		t.Fatal("ttl 过了应重扫")
	}
}
