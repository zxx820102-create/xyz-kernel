package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type gitCommitStats struct {
	hash       string
	files      map[string]int
	totalLines int
}

type hotspotEntry struct {
	file    string
	commits int
	lines   int
	score   float64
}

type temporalCoupling struct {
	fileA    string
	fileB    string
	coChange int
	ratio    float64
}

type hotspotReport struct {
	totalCommits      int
	meaningfulCommits int
	filteredNoise     int
	avgFilesPerCommit float64
	medianFiles       int
	hotspots          []hotspotEntry
	couplings         []temporalCoupling
}

func cmdHotspot(args []string) {
	root := argOr(args, 2, ".")
	limit := 150
	if len(args) > 3 {
		if n, err := strconv.Atoi(args[3]); err == nil && n > 0 {
			limit = n
		}
	}
	rep, err := analyzeGitHotspots(root, limit)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hotspot: %v\n", err)
		os.Exit(1)
	}
	printHotspotReport(rep)
}

func analyzeGitHotspots(repoRoot string, maxCommits int) (hotspotReport, error) {
	out, err := exec.Command("git", "-C", repoRoot, "log", "--no-merges",
		fmt.Sprintf("-n%d", maxCommits), "--numstat", "--format=COMMIT:%H").Output()
	if err != nil {
		return hotspotReport{}, fmt.Errorf("git log failed: %w", err)
	}
	commits := parseGitNumstat(string(out))
	return computeHotspotReport(repoRoot, commits), nil
}

func parseGitNumstat(raw string) []gitCommitStats {
	var commits []gitCommitStats
	var cur *gitCommitStats
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "COMMIT:") {
			commits = append(commits, gitCommitStats{
				hash:  strings.TrimPrefix(line, "COMMIT:"),
				files: map[string]int{},
			})
			cur = &commits[len(commits)-1]
			continue
		}
		if cur == nil {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		add, err1 := strconv.Atoi(parts[0])
		del, err2 := strconv.Atoi(parts[1])
		if err1 != nil || err2 != nil {
			continue
		}
		path := parts[len(parts)-1]
		cur.files[path] += add + del
		cur.totalLines += add + del
	}
	return commits
}

func isProdGoFile(path string) bool {
	return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
}

func computeHotspotReport(repoRoot string, commits []gitCommitStats) hotspotReport {
	rep := hotspotReport{totalCommits: len(commits)}
	fileCommits := map[string]int{}
	pairCommits := map[[2]string]int{}
	var fileCounts []int

	for _, c := range commits {
		prodFiles := collectProdFiles(c.files)
		// Filter out version-only / trivial noise (<=2 lines) and bulk sweeps (>=40 files).
		if len(prodFiles) == 0 || c.totalLines <= 2 || len(c.files) >= 40 {
			rep.filteredNoise++
			continue
		}
		rep.meaningfulCommits++
		fileCounts = append(fileCounts, len(c.files))
		for i, f := range prodFiles {
			fileCommits[f]++
			for j := i + 1; j < len(prodFiles); j++ {
				pairCommits[[2]string{f, prodFiles[j]}]++
			}
		}
	}

	if len(fileCounts) > 0 {
		sum := 0
		for _, n := range fileCounts {
			sum += n
		}
		sort.Ints(fileCounts)
		rep.avgFilesPerCommit = float64(sum) / float64(len(fileCounts))
		rep.medianFiles = fileCounts[len(fileCounts)/2]
	}

	rep.hotspots = rankHotspots(repoRoot, fileCommits)
	rep.couplings = rankCouplings(fileCommits, pairCommits)
	return rep
}

func collectProdFiles(files map[string]int) []string {
	var out []string
	for f := range files {
		if isProdGoFile(f) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func countFileLines(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return 0
	}
	return physicalLines(raw)
}

func physicalLines(raw []byte) int {
	n := bytes.Count(raw, []byte("\n"))
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		n++
	}
	return n
}

func historyStatus(rep hotspotReport) string {
	if rep.meaningfulCommits < 3 {
		return "insufficient_history"
	}
	return "descriptive_only"
}

func rankHotspots(repoRoot string, fileCommits map[string]int) []hotspotEntry {
	var list []hotspotEntry
	for f, cnt := range fileCommits {
		lines := countFileLines(filepath.Join(repoRoot, f))
		if lines == 0 {
			continue
		}
		list = append(list, hotspotEntry{
			file:    f,
			commits: cnt,
			lines:   lines,
			score:   float64(cnt) * (float64(lines) / 100.0),
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score != list[j].score {
			return list[i].score > list[j].score
		}
		return list[i].file < list[j].file
	})
	if len(list) > 8 {
		list = list[:8]
	}
	return list
}

func rankCouplings(fileCommits map[string]int, pairCommits map[[2]string]int) []temporalCoupling {
	var list []temporalCoupling
	for pair, co := range pairCommits {
		if co < 3 {
			continue
		}
		denom := fileCommits[pair[0]]
		if fileCommits[pair[1]] < denom {
			denom = fileCommits[pair[1]]
		}
		if denom == 0 {
			continue
		}
		ratio := float64(co) / float64(denom)
		if ratio < 0.50 {
			continue
		}
		list = append(list, temporalCoupling{
			fileA: pair[0], fileB: pair[1], coChange: co, ratio: ratio,
		})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].coChange != list[j].coChange {
			return list[i].coChange > list[j].coChange
		}
		if list[i].ratio != list[j].ratio {
			return list[i].ratio > list[j].ratio
		}
		if list[i].fileA != list[j].fileA {
			return list[i].fileA < list[j].fileA
		}
		return list[i].fileB < list[j].fileB
	})
	if len(list) > 8 {
		list = list[:8]
	}
	return list
}

func printHotspotReport(rep hotspotReport) {
	fmt.Println("======================================================================")
	fmt.Println("  XYZ GIT HOTSPOT + TEMPORAL COUPLING + CHANGE AMPLIFICATION")
	fmt.Println("======================================================================")
	fmt.Printf("Commits scanned=%d | meaningful=%d | filtered_noise=%d | change_amp(avg=%.1f, med=%d files/commit)\n",
		rep.totalCommits, rep.meaningfulCommits, rep.filteredNoise, rep.avgFilesPerCommit, rep.medianFiles)
	fmt.Printf("history_status=%s (coupling requires at least three co-changes; absence is not safety)\n", historyStatus(rep))
	if rep.meaningfulCommits == 0 {
		fmt.Println("No eligible commits. No historical ranking available. Run doctor --all for static checks.")
		return
	}
	fmt.Println("TOP SIZE x COMMIT FREQUENCY (non-test Go files, not AST complexity):")
	for _, h := range rep.hotspots {
		fmt.Printf("  -> %-42s commits=%2d | lines=%3d | score=%.1f\n", h.file, h.commits, h.lines, h.score)
	}
	fmt.Println("TOP TEMPORAL COUPLINGS (co-changed >=3x, ratio >=50%):")
	if len(rep.couplings) == 0 {
		fmt.Println("  -> (none above threshold)")
	}
	for _, c := range rep.couplings {
		fmt.Printf("  -> %s <-> %s | co=%d (%.0f%%)\n", c.fileA, c.fileB, c.coChange, c.ratio*100)
	}
	fmt.Println("======================================================================")
}
