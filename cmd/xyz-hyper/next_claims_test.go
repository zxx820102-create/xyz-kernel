package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTasks(t *testing.T, dir string) {
	t.Helper()
	doc := `{
  "schema": "xyz-tasks-v1",
  "tasks": [
    {"id": "A1", "track": "s", "level": "builder", "status": "open", "title": "a", "files": [], "verify_cmd": "x"},
    {"id": "B2", "track": "s", "level": "builder", "status": "open", "title": "b", "files": [], "verify_cmd": "x"},
    {"id": "C3", "track": "s", "level": "tiny", "status": "done", "title": "c", "files": [], "verify_cmd": "x"}
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, "TASKS.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNextSkipsClaimedTasks(t *testing.T) {
	dir := t.TempDir()
	writeTasks(t, dir)
	rec, err := buildNextTaskRecipeWith(dir, "", "", map[string]bool{"A1": true})
	if err != nil || rec.Task.ID != "B2" || rec.Remaining != 1 || rec.ClaimedN != 1 || len(rec.Claimed) != 1 || rec.Claimed[0] != "A1" || rec.TaskClaimed {
		t.Fatalf("expected B2 with A1 skipped, got err=%v rec=%+v", err, rec)
	}
	raw, _ := json.Marshal(rec)
	if !strings.Contains(string(raw), `"claimed":["A1"]`) || !strings.Contains(string(raw), `"claimed_count":1`) {
		t.Fatalf("json missing claimed fields: %s", raw)
	}
	// explicit ask for a claimed task still works but is flagged
	rec, err = buildNextTaskRecipeWith(dir, "a1", "", map[string]bool{"A1": true})
	if err != nil || rec.Task.ID != "A1" || !rec.TaskClaimed {
		t.Fatalf("explicit claimed task must be flagged: err=%v rec=%+v", err, rec)
	}
	// everything claimed -> clear error, not a silent pick
	if _, err = buildNextTaskRecipeWith(dir, "", "", map[string]bool{"A1": true, "B2": true}); err == nil || !strings.Contains(err.Error(), "already claimed") {
		t.Fatalf("expected all-claimed error, got %v", err)
	}
}

func TestParseClaimedRefs(t *testing.T) {
	got := parseClaimedRefs("refs/heads/feat/R1\nrefs/remotes/origin/feat/a2\nrefs/heads/feat/\nrefs/heads/main\n")
	if !got["R1"] || !got["A2"] || len(got) != 2 {
		t.Fatalf("unexpected claimed set: %v", got)
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestClaimedTaskIDsReadsRealGitRefs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "init")
	gitIn(t, dir, "branch", "feat/B2")
	gitIn(t, dir, "update-ref", "refs/remotes/origin/feat/A1", "HEAD")
	got := claimedTaskIDs(dir)
	if !got["B2"] || !got["A1"] || len(got) != 2 {
		t.Fatalf("expected A1+B2 claimed from local+remote refs, got %v", got)
	}
	if n := len(claimedTaskIDs(t.TempDir())); n != 0 {
		t.Fatalf("non-repo folder must claim nothing, got %d", n)
	}
}

func TestMarkTaskDonePreservesFormatting(t *testing.T) {
	dir := t.TempDir()
	writeTasks(t, dir)
	path := filepath.Join(dir, "TASKS.json")
	before, _ := os.ReadFile(path)
	if err := markTaskDone(path, "B2"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	want := strings.Replace(string(before), `"id": "B2", "track": "s", "level": "builder", "status": "open"`, `"id": "B2", "track": "s", "level": "builder", "status": "done"`, 1)
	if string(after) != want {
		t.Fatalf("only B2 status may change.\nwant:\n%s\ngot:\n%s", want, after)
	}
	for _, id := range []string{"B2", "ZZ", "A"} {
		if err := markTaskDone(path, id); err == nil {
			t.Fatalf("marking %q must error (already done / unknown / prefix)", id)
		}
	}
}

func TestUnknownCommandHintIsAbsolute(t *testing.T) {
	root := t.TempDir()
	writeTasks(t, root)
	_ = os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o644)
	exe := filepath.Join(root, "bin", "xyz-hyper")
	hint := unknownCommandHint(exe, t.TempDir())
	if !strings.Contains(hint, exe+" <command>") || !strings.Contains(hint, "cd "+root) {
		t.Fatalf("hint must give absolute exe and repo cd: %s", hint)
	}
	if h := unknownCommandHint(filepath.Join(t.TempDir(), "xyz-hyper"), t.TempDir()); !strings.Contains(h, "cd into your xyz-kernel checkout") {
		t.Fatalf("fallback hint missing: %s", h)
	}
}
