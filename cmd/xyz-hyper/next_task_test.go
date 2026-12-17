package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeNextTaskFixture writes a small fixed TASKS.json into a fresh temp dir so these tests
// never depend on the live ledger's open/done state. Layout:
//
//	H1 human open | T1 tiny open | B1 builder open | B2 builder open (claimed by another window)
//	X1 architect open | D1 builder done
func writeNextTaskFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	doc := `{
  "schema": "xyz-tasks-v1",
  "tasks": [
    {"id": "H1", "track": "human", "level": "human", "status": "open", "title": "h", "files": [], "verify_cmd": "make finish"},
    {"id": "T1", "track": "tiny", "level": "tiny", "status": "open", "title": "t", "files": [], "verify_cmd": "make finish"},
    {"id": "B1", "track": "build", "level": "builder", "status": "open", "title": "b1", "files": [], "verify_cmd": "go test ./b1"},
    {"id": "B2", "track": "build", "level": "builder", "status": "open", "title": "b2", "files": [], "verify_cmd": "go test ./b2"},
    {"id": "X1", "track": "arch", "level": "architect", "status": "open", "title": "x", "files": [], "verify_cmd": "make finish"},
    {"id": "D1", "track": "build", "level": "builder", "status": "done", "title": "d", "files": [], "verify_cmd": "go test ./d1"}
  ]
}
`
	if err := os.WriteFile(filepath.Join(dir, "TASKS.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBuildNextTaskRecipeDefaultAndByID(t *testing.T) {
	repoRoot := writeNextTaskFixture(t)
	rec, err := buildNextTaskRecipeWith(repoRoot, "", "", map[string]bool{})
	if err != nil {
		t.Fatalf("BuildNextTaskRecipe default failed: %v", err)
	}
	if rec.Task.ID != "H1" || rec.Remaining != 5 || rec.VerifyCmd == "" {
		t.Fatalf("expected first open task H1 with 5 remaining, got: %+v", rec)
	}

	b1, err := buildNextTaskRecipeWith(repoRoot, "B1", "", map[string]bool{})
	if err != nil || b1.Task.ID != "B1" || b1.VerifyCmd != "go test ./b1" || b1.TaskClaimed {
		t.Fatalf("BuildNextTaskRecipe(B1) failed: %v %+v", err, b1)
	}

	for _, lvl := range []string{"human", "tiny", "builder", "architect"} {
		got, lErr := buildNextTaskRecipeWith(repoRoot, "", lvl, map[string]bool{})
		if lErr != nil || got.Task.Level != lvl {
			t.Fatalf("level %q failed: err=%v got=%+v", lvl, lErr, got)
		}
	}

	if _, err := buildNextTaskRecipeWith(repoRoot, "NONEXISTENT-999", "", map[string]bool{}); err == nil {
		t.Fatalf("expected error for nonexistent task ID")
	}
}

func TestBuildNextTaskRecipeIgnoresDoneAndFlagsClaimed(t *testing.T) {
	repoRoot := writeNextTaskFixture(t)

	// a done task is not pickable, even by explicit ID
	if _, err := buildNextTaskRecipeWith(repoRoot, "D1", "", map[string]bool{}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("done task D1 must not be pickable, got err=%v", err)
	}

	// automatic pick within a level skips the claimed task
	got, err := buildNextTaskRecipeWith(repoRoot, "", "builder", map[string]bool{"B1": true})
	if err != nil || got.Task.ID != "B2" || got.ClaimedN != 1 || got.TaskClaimed {
		t.Fatalf("expected B2 with B1 skipped, got err=%v rec=%+v", err, got)
	}

	// explicit ask for a claimed task still works but is flagged
	got, err = buildNextTaskRecipeWith(repoRoot, "b2", "", map[string]bool{"B2": true})
	if err != nil || got.Task.ID != "B2" || !got.TaskClaimed {
		t.Fatalf("explicit claimed task must be flagged: err=%v rec=%+v", err, got)
	}
}
