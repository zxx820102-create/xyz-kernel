package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NextTaskRecipe is a deterministic, zero-ambiguity execution recipe generated directly
// from TASKS.json so even a small/weak AI model or first-time human contributor can
// complete one verified improvement safely without guessing.
type NextTaskRecipe struct {
	Task        TaskItem `json:"task"`
	Remaining   int      `json:"remaining_open_tasks"`
	Claimed     []string `json:"claimed"`
	ClaimedN    int      `json:"claimed_count"`
	TaskClaimed bool     `json:"task_claimed"`
	WorktreeCmd string   `json:"worktree_cmd"`
	VerifyCmd   string   `json:"verify_cmd"`
	FinalGate   string   `json:"final_gate"`
	Rules       []string `json:"rules"`
}

// BuildNextTaskRecipe picks the highest-priority open task matching taskID or level
// (human | tiny | builder | architect) from TASKS.json and compiles an exact step-by-step recipe.
// Tasks another window already claimed (local branch feat/<ID> or origin/feat/<ID>) are skipped
// when picking automatically; asking for an ID explicitly still works and sets task_claimed.
func BuildNextTaskRecipe(repoRoot, taskID, level string) (NextTaskRecipe, error) {
	return buildNextTaskRecipeWith(repoRoot, taskID, level, claimedTaskIDs(repoRoot))
}

func buildNextTaskRecipeWith(repoRoot, taskID, level string, claimed map[string]bool) (NextTaskRecipe, error) {
	open := loadOpenTasks(filepath.Join(repoRoot, "TASKS.json"))
	if len(open) == 0 {
		return NextTaskRecipe{}, fmt.Errorf("no open tasks found in TASKS.json")
	}
	var pool []TaskItem
	for _, t := range open {
		if level == "" || strings.EqualFold(t.Level, level) {
			pool = append(pool, t)
		}
	}
	if len(pool) == 0 {
		return NextTaskRecipe{}, fmt.Errorf("no open tasks for level %q (try: human, tiny, builder, architect)", level)
	}
	free, taken := splitClaimed(pool, claimed)
	if taskID == "" && len(free) == 0 {
		return NextTaskRecipe{}, fmt.Errorf("all %d open task(s) are already claimed by other windows (%s); pick one with an explicit ID only if it is yours, or wait for one to land",
			len(taken), strings.Join(taskIDs(taken), ", "))
	}
	chosen := TaskItem{}
	if len(free) > 0 {
		chosen = free[0]
	}
	if taskID != "" {
		found := false
		for _, t := range pool {
			if strings.EqualFold(t.ID, taskID) {
				chosen = t
				found = true
				break
			}
		}
		if !found {
			return NextTaskRecipe{}, fmt.Errorf("open task %q not found in TASKS.json", taskID)
		}
	}
	return NextTaskRecipe{
		Task:        chosen,
		Remaining:   len(free),
		Claimed:     taskIDs(taken),
		ClaimedN:    len(taken),
		TaskClaimed: claimed[strings.ToUpper(chosen.ID)],
		WorktreeCmd: fmt.Sprintf("make worktree TASK=%s", chosen.ID),
		VerifyCmd:   chosen.VerifyCmd,
		FinalGate:   "make finish",
		Rules: []string{
			"Zero external third-party dependencies in go.mod (Go stdlib only).",
			"Never hardcode local host paths, keys, or personal data.",
			"Keep files <=450 lines and functions CC<18.",
			"Do NOT edit TASKS.json in your branch; the merger marks the task done (see docs/MERGE.md).",
			"Antifragile Rule: if ANY step confuses you or fails, report the exact error as a 3-line issue — spotting friction is itself a valuable contribution!",
		},
	}, nil
}

func runNextTaskCLI(repoRoot string, args []string) {
	asJSON := false
	taskID := ""
	level := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--json" {
			asJSON = true
		} else if a == "--level" && i+1 < len(args) {
			i++
			level = args[i]
		} else if !strings.HasPrefix(a, "-") && taskID == "" {
			taskID = a
		}
	}
	rec, err := BuildNextTaskRecipe(repoRoot, taskID, level)
	if err != nil {
		fmt.Fprintf(os.Stderr, "XYZ NEXT TASK: %v\n", err)
		os.Exit(1)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rec)
		return
	}
	fmt.Printf("========================================================================\n")
	fmt.Printf("  XYZ NEXT VERIFIED TASK [%s · %s] (%d unclaimed open)\n", rec.Task.ID, rec.Task.Track, rec.Remaining)
	fmt.Printf("========================================================================\n")
	fmt.Printf("Goal   : %s\n", rec.Task.Title)
	if rec.ClaimedN > 0 {
		fmt.Printf("Claimed: %d already taken by other windows (已被领走 %d 张): %s\n", rec.ClaimedN, rec.ClaimedN, strings.Join(rec.Claimed, ", "))
	}
	if rec.TaskClaimed {
		fmt.Printf("WARNING: %s already has a branch feat/%s — continue only if it is YOUR window's task.\n", rec.Task.ID, rec.Task.ID)
	}
	fmt.Printf("Files  : %s\n", strings.Join(rec.Task.Files, ", "))
	fmt.Printf("\nExact Safe Steps (works for any human or any AI model):\n")
	fmt.Printf("  Step 1 (Isolate) : %s\n", rec.WorktreeCmd)
	fmt.Printf("  Step 2 (Inspect) : go run ./cmd/xyz-hyper sig <keyword>\n")
	fmt.Printf("  Step 3 (Verify)  : %s\n", rec.VerifyCmd)
	fmt.Printf("  Step 4 (Finish)  : Do NOT touch TASKS.json. Run %s, then commit with \"Closes %s\" in the message.\n", rec.FinalGate, rec.Task.ID)
	fmt.Printf("                     The merger marks it done at merge time (make land TASK=%s, see docs/MERGE.md).\n", rec.Task.ID)
	fmt.Printf("\nHard Guardrails (enforced by 'make gate' & pre-commit hook):\n")
	for _, r := range rec.Rules {
		fmt.Printf("  - %s\n", r)
	}
	fmt.Printf("========================================================================\n")
}
