package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// generateCodexGenome uses the shared Go stdlib AST scanner (repo_ast.go) to auto-extract a compact,
// always-accurate, token-minimal Codebase DNA Card (`CODEX-GENOME.md`).
func generateCodexGenome(srcDir, outPath string) {
	files, err := ScanRepoAST(srcDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read dir: %v\n", err)
		os.Exit(1)
	}

	byMod := make(map[core.CanonicalModule][]RepoFileAST)
	totalFiles, totalTypes, totalFuncs := 0, 0, 0
	for _, fd := range files {
		mod := core.ClassifyFileToCanonicalModule(fd.Name)
		byMod[mod] = append(byMod[mod], fd)
		totalFiles++
		totalTypes += len(fd.Types)
		totalFuncs += len(fd.Funcs)
	}

	modOrder := []struct {
		Key  core.CanonicalModule
		Desc string
	}{
		{core.ModFormat, "基因（.xyz v2.0 通用乐高卡口 · CoW 多代理分支）"},
		{core.ModStorage, "记忆（16分片写入压缩活库 · 38ns 零分配检索 · 418µs 冷启）"},
		{core.ModCrypto, "主权（黄金加密边界 · X25519 前向保密 · UCAN 级联撤销 · 自动卫生）"},
		{core.ModNet, "连接（GF256 里德-所罗门 0-RTT · 默克尔差异 · P2C 宇宙导航 · SOCKS5）"},
		{core.ModLife, "演化（XYZ-Lang 活态可暂停执行 · 12维 NSGA-II · 不崩热升级 · 因果智慧图）"},
		{core.ModCommons, "星愿（83亿人自愿心愿互助公地 · 持久化分布式星愿海）"},
		{core.ModReality, "现实（感官/人类疗愈/具身机器人真实结果反馈桥）"},
	}

	var sb strings.Builder
	sb.WriteString("# XYZ CODEX-GENOME（代码基因图谱 · 任何模型 10 秒全息读懂全盘）\n\n")
	sb.WriteString(fmt.Sprintf("> 自动由 Go AST 解析器实时提取（永不过时）｜生成时间：%s｜共 **%d 个源码文件 · %d 个导出类型 · %d 个导出函数**\n\n",
		time.Now().Format("2006-01-02 15:04:05 MST"), totalFiles, totalTypes, totalFuncs))
	sb.WriteString("## 一条命令全量验证（任何新窗口/模型开工前必跑）\n```bash\ngo test -race -count=1 ./... && ./bin/xyz-hyper-darwin-arm64 evolve && python3 -B verify_xyz_v2.py bin/xyz-civilization-kernel-v2.xyz && ./bin/xyz-verify-rust bin/xyz-civilization-kernel-v2.xyz\n```\n\n")
	sb.WriteString("## 七大永久文明积木（统一卡口：`.xyz` v2.0）\n\n")

	for _, m := range modOrder {
		list := byMod[m.Key]
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		sb.WriteString(fmt.Sprintf("### %s — %s（%d 文件）\n", m.Key, m.Desc, len(list)))
		for _, fd := range list {
			tStr := strings.Join(fd.Types, ", ")
			if len(fd.Funcs) > 6 {
				fd.Funcs = append(fd.Funcs[:6], fmt.Sprintf("+%d more", len(fd.Funcs)-6))
			}
			fStr := strings.Join(fd.Funcs, ", ")
			sb.WriteString(fmt.Sprintf("- **`%s`**: types=[%s] | funcs=[%s]\n", fd.Name, tStr, fStr))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 跨学科冲突转化矩阵（化冲突为更高阶涌现）\n\n")
	for _, syn := range core.CanonicalInterdisciplinarySyntheses() {
		sb.WriteString(fmt.Sprintf("- **%s ⇄ %s**：冲突=%s → **涌现解**：%s（`%s`）\n",
			syn.ThesisDiscipline, syn.AntithesisDiscipline, syn.Conflict, syn.SynthesisMechanism, syn.VerifiedByFile))
	}
	sb.WriteString("\n## 自动卫生合并建议（保持大道至简）\n\n")
	if hy, hErr := core.RunCodebaseHygieneAudit(srcDir); hErr == nil {
		for _, hint := range hy.MergeHints {
			sb.WriteString("- " + hint + "\n")
		}
	}
	sb.WriteString("\n")

	if err := os.WriteFile(outPath, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write genome: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("GENERATED AST CODEX-GENOME: %s (%d files, %d types, %d funcs, %d bytes)\n",
		outPath, totalFiles, totalTypes, totalFuncs, sb.Len())
}
