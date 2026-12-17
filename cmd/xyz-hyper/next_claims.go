package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// claimedTaskIDs returns the set of task IDs (upper-cased) that some window has already
// claimed: a local branch feat/<ID> or a remote-tracking ref refs/remotes/origin/feat/<ID>.
// A missing git or a non-repo folder yields an empty set (nothing is hidden from you).
func claimedTaskIDs(repoRoot string) map[string]bool {
	out, err := exec.Command("git", "-C", repoRoot, "for-each-ref", "--format=%(refname)",
		"refs/heads/feat", "refs/remotes/origin/feat").Output()
	if err != nil {
		return map[string]bool{}
	}
	return parseClaimedRefs(string(out))
}

// parseClaimedRefs turns `git for-each-ref` output into the claimed-ID set.
func parseClaimedRefs(refs string) map[string]bool {
	claimed := map[string]bool{}
	for _, ref := range strings.Split(refs, "\n") {
		ref = strings.TrimSpace(ref)
		for _, prefix := range []string{"refs/heads/feat/", "refs/remotes/origin/feat/"} {
			if id := strings.TrimPrefix(ref, prefix); id != ref && id != "" {
				claimed[strings.ToUpper(id)] = true
			}
		}
	}
	return claimed
}

// splitClaimed partitions pool into free and claimed tasks (order preserved).
func splitClaimed(pool []TaskItem, claimed map[string]bool) (free []TaskItem, taken []TaskItem) {
	for _, t := range pool {
		if claimed[strings.ToUpper(t.ID)] {
			taken = append(taken, t)
		} else {
			free = append(free, t)
		}
	}
	return free, taken
}

func taskIDs(ts []TaskItem) []string {
	ids := make([]string, 0, len(ts))
	for _, t := range ts {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)
	return ids
}

// markTaskDone flips one task's status from "open" to "done" in a TASKS.json file while
// keeping every other byte (formatting, order) untouched. Used by `make land` so that only
// the merger — never a feature branch — edits TASKS.json.
func markTaskDone(path, id string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	re := regexp.MustCompile(`("id":\s*"` + regexp.QuoteMeta(id) + `"[^}]*?"status":\s*)"open"`)
	if !re.Match(raw) {
		return fmt.Errorf("task %q not found with status \"open\" in %s", id, path)
	}
	done := re.ReplaceAll(raw, []byte(`${1}"done"`))
	return os.WriteFile(path, done, 0o644)
}

func cmdMarkDone(args []string) {
	if len(args) < 3 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper mark-done <TASK-ID> [path/to/TASKS.json]\n")
		os.Exit(2)
	}
	path := argOr(args, 3, "TASKS.json")
	if err := markTaskDone(path, args[2]); err != nil {
		fmt.Fprintf(os.Stderr, "MARK-DONE FAILED: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("MARKED DONE: %s in %s\n", args[2], path)
}

// findRepoRoot walks up from start looking for a folder holding both go.mod and TASKS.json.
func findRepoRoot(start string) string {
	dir := start
	for i := 0; i < 8 && dir != "" && dir != string(filepath.Separator); i++ {
		if fileExists(filepath.Join(dir, "go.mod")) && fileExists(filepath.Join(dir, "TASKS.json")) {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

// unknownCommandHint explains, with absolute paths, how to run xyz-hyper correctly.
func unknownCommandHint(exe, cwd string) string {
	root := findRepoRoot(filepath.Dir(exe))
	if root == "" {
		root = findRepoRoot(cwd)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Full usage : %s <command> [args]   (try: %s help)\n", exe, exe)
	if root != "" {
		fmt.Fprintf(&b, "Most commands (next, gate, onboard, doctor, heal ...) read files relative to the repo, so first:\n")
		fmt.Fprintf(&b, "  cd %s && %s <command>\n", root, exe)
	} else {
		fmt.Fprintf(&b, "Most commands read files relative to the repo, so first: cd into your xyz-kernel checkout (the folder holding go.mod and TASKS.json).\n")
	}
	return b.String()
}
