package main

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	lensMaxTargets   = 6 // 每个资产最多连几个内核文件
	lensMaxTaskHints = 4 // 最多列几条公开入口
	lensCacheTTL     = 3 * time.Second
)

// lensAsset represents one real human experience cartridge or architecture decision
// living alongside code organs in the repository.
type lensAsset struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"` // "cartridge" | "adr" | "guide"
	Title   string   `json:"title"`
	Path    string   `json:"path"`
	Entries int      `json:"entries"`
	Targets []string `json:"targets"` // real kernel/*.go filenames linked by actual content
}

// evolutionLoopState captures the live 4-stage natural-selection loop derived
// directly from the local repository (zero fabricated metrics).
type evolutionLoopState struct {
	Scanned        bool        `json:"scanned"` // kernel/ 下读到了 .go 文件；false＝当前目录不是仓库，其余数字都没读到
	Hotspots       int         `json:"hotspots"`
	CartridgeCount int         `json:"cartridge_count"`
	CartridgeRows  int         `json:"cartridge_rows"`
	ADRCount       int         `json:"adr_count"`
	OpenTaskHints  []string    `json:"open_task_hints"`
	Assets         []lensAsset `json:"assets"`
}

func registerEvolutionLensRoutes(mux *http.ServeMux, repoRoot string) {
	c := &lensCache{ttl: lensCacheTTL}
	mux.HandleFunc("/api/lens", func(w http.ResponseWriter, r *http.Request) {
		writeWarmJSON(w, c.get(repoRoot))
	})
}

// lensCache 把扫描结果留几秒：每次请求都跑 doctor 太重。
type lensCache struct {
	mu  sync.Mutex
	ttl time.Duration
	at  time.Time
	st  evolutionLoopState
}

func (c *lensCache) get(repoRoot string) evolutionLoopState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < c.ttl {
		return c.st
	}
	c.st, c.at = scanEvolutionLens(repoRoot), time.Now()
	return c.st
}

func scanEvolutionLens(repoRoot string) evolutionLoopState {
	kernelFiles := listKernelGoFiles(filepath.Join(repoRoot, "kernel"))
	hotspots := 0
	if len(kernelFiles) > 0 { // 没读到 kernel/ 就不跑 doctor，也不报「健康」
		hotspots = len(runCodeSelfDoctor(filepath.Join(repoRoot, "kernel")))
	}

	var assets []lensAsset
	cartCount, cartRows := 0, 0
	cartDir := filepath.Join(repoRoot, "examples", "cartridges")
	_ = filepath.WalkDir(cartDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".tsv") {
			return nil
		}
		raw, rErr := os.ReadFile(p)
		if rErr != nil {
			return nil
		}
		rows := countDataLines(string(raw))
		rel, _ := filepath.Rel(repoRoot, p)
		cartCount++
		cartRows += rows
		assets = append(assets, lensAsset{
			ID:      "card:" + d.Name(),
			Kind:    "cartridge",
			Title:   strings.TrimSuffix(d.Name(), ".tsv"),
			Path:    filepath.ToSlash(rel),
			Entries: rows,
			Targets: matchKernelTargets(string(raw), kernelFiles),
		})
		return nil
	})

	adrCount := 0
	adrDir := filepath.Join(repoRoot, "docs", "adr")
	if entries, err := os.ReadDir(adrDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			p := filepath.Join(adrDir, e.Name())
			raw, rErr := os.ReadFile(p)
			if rErr != nil {
				continue
			}
			adrCount++
			assets = append(assets, lensAsset{
				ID:      "adr:" + e.Name(),
				Kind:    "adr",
				Title:   extractMarkdownTitle(string(raw), e.Name()),
				Path:    "docs/adr/" + e.Name(),
				Entries: 1,
				Targets: matchKernelTargets(string(raw), kernelFiles),
			})
		}
	}

	sort.Slice(assets, func(i, j int) bool { return assets[i].ID < assets[j].ID })
	return evolutionLoopState{
		Scanned:        len(kernelFiles) > 0,
		Hotspots:       hotspots,
		CartridgeCount: cartCount,
		CartridgeRows:  cartRows,
		ADRCount:       adrCount,
		OpenTaskHints:  scanGoodFirstTasks(filepath.Join(repoRoot, "docs", "GOOD-FIRST-TASKS.md")),
		Assets:         assets,
	}
}

func listKernelGoFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func countDataLines(content string) int {
	n := 0
	sc := bufio.NewScanner(strings.NewReader(content))
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if first {
			first = false
			continue
		}
		n++
	}
	return n
}

func extractMarkdownTitle(content, fallback string) string {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return strings.TrimSuffix(fallback, ".md")
}

func scanGoodFirstTasks(path string) []string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var hints []string
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			h := strings.TrimSpace(strings.TrimLeft(line, "#"))
			if h != "" && len(hints) < lensMaxTaskHints {
				hints = append(hints, h)
			}
		}
	}
	return hints
}

type targetKeywordRule struct {
	keywords []string
	match    string
}

var lensKeywordRules = []targetKeywordRule{
	{keywords: []string{"merkle", "默克尔"}, match: "merkle"},
	{keywords: []string{"gf256", "reed", "里德所罗门"}, match: "reed"},
	{keywords: []string{"capsule", "xyz-v2", "胶囊"}, match: "capsule"},
	{keywords: []string{"calm", "consensus", "共识", "nervous"}, match: "nervous"},
	{keywords: []string{"consent", "授权", "主权"}, match: "consent"},
	{keywords: []string{"wish", "heal", "星愿", "疗愈"}, match: "wish"},
	{keywords: []string{"pareto", "evolution", "演化", "dna"}, match: "dna"},
	{keywords: []string{"store", "wal", "mmap", "分卷"}, match: "store"},
}

func matchKernelTargets(content string, kernelFiles []string) []string {
	low := strings.ToLower(content)
	seen := map[string]bool{}
	var out []string
	for _, f := range kernelFiles {
		stem := strings.TrimSuffix(f, ".go")
		if strings.Contains(low, strings.ToLower(f)) || (len(stem) >= 6 && strings.Contains(low, strings.ToLower(stem))) {
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	for _, rule := range lensKeywordRules {
		if !containsAny(low, rule.keywords) {
			continue
		}
		for _, f := range kernelFiles {
			if strings.Contains(strings.ToLower(f), rule.match) && !seen[f] {
				seen[f] = true
				out = append(out, f)
				break
			}
		}
	}
	if len(out) > lensMaxTargets {
		out = out[:lensMaxTargets]
	}
	return out
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
