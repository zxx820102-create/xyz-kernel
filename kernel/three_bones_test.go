package kernel

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestJEPAOnlineLearningDistinguishesActionsHonestly(t *testing.T) {
	m := NewJEPAWorldModel()
	distressed := OrganSnapshot{0.40, 0.45, 0.50, 0.90, 0.85, 0.85, 0.85, 0.85}
	healthy := OrganSnapshot{0.92, 0.92, 0.92, 0.92, 0.92, 0.92, 0.92, 0.92}

	if _, _, _, trained := m.PlanWithHonesty(distressed); trained {
		t.Fatalf("fresh untrained JEPA must report trained=false")
	}

	// Train online: ActionPrefetchBrain moves distressed -> healthy; ActionHold stays distressed.
	var firstErr, lastErr float64
	for step := 0; step < 30; step++ {
		e := m.ObserveTransition(distressed, healthy, ActionPrefetchBrain)
		if step == 0 {
			firstErr = e
		}
		lastErr = e
		m.ObserveTransition(distressed, distressed, ActionHold)
	}
	if lastErr >= firstErr {
		t.Fatalf("expected JEPA prediction error to drop with online learning: first=%.4f last=%.4f", firstErr, lastErr)
	}
	act, _, reflex, trained := m.PlanWithHonesty(distressed)
	if !trained || reflex {
		t.Fatalf("expected trained=true, reflex=false; got trained=%v reflex=%v", trained, reflex)
	}
	if act != ActionPrefetchBrain {
		t.Fatalf("expected trained JEPA to choose ActionPrefetchBrain (%d), got %d", ActionPrefetchBrain, act)
	}
}

func TestControlledABEvolutionMeasuresRealStoreAndRejectsNoop(t *testing.T) {
	res, err := RunControlledABEvolution(t.TempDir(), 4, 16)
	if err != nil {
		t.Fatalf("RunControlledABEvolution: %v", err)
	}
	if !res.OutputsMatch || res.BaselineNs <= 0 || res.CandidateNs <= 0 {
		t.Fatalf("unexpected A/B result: %+v", res)
	}
	noop, err := RunControlledABEvolution(t.TempDir(), 64, 64)
	if err != nil {
		t.Fatalf("noop A/B: %v", err)
	}
	if noop.Promoted || noop.RejectReason != "NO_PARAMETER_CHANGE" {
		t.Fatalf("score-only/noop change must never promote: %+v", noop)
	}
}

func TestDurableRuntimeLedgerPreventsDuplicateExecAfterCrash(t *testing.T) {
	src := "EXT.CALL send|idem-42|hello-world\nHALT"
	cp := NewDurableCheckpoint("task-idem-1", src)
	dir := t.TempDir()
	preCrashXYZ := filepath.Join(dir, "pre.xyz")
	if _, err := SaveCheckpointToXYZ(preCrashXYZ, "main", "agent-a", cp); err != nil {
		t.Fatalf("save pre-crash checkpoint: %v", err)
	}

	// Simulate an external receiver/ledger that persists receipts independently of checkpoints.
	ledger := map[string]string{}
	execCount := 0
	policy := RuntimePolicy{
		AllowedPerms: map[string]bool{"send": true},
		ExternalExec: func(perm, idemKey, payload string) (string, error) {
			execCount++
			return fmt.Sprintf("rcpt-%d", execCount), nil
		},
		LookupReceipt: func(taskID, idemKey string) (string, bool) {
			v, ok := ledger[taskID+"|"+idemKey]
			return v, ok
		},
		RecordReceipt: func(taskID, idemKey, receipt string) error {
			ledger[taskID+"|"+idemKey] = receipt
			return nil
		},
	}

	// Run 1 executes EXT.CALL, records receipt in ledger, then CRASHES before saving checkpoint!
	if _, _, err := StepDurable(cp, 1, policy); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if execCount != 1 {
		t.Fatalf("expected 1 external execution, got %d", execCount)
	}

	// Run 2 loads the OLD pre-crash checkpoint and resumes: must replay from ledger with 0 duplicate exec!
	restored, err := LoadCheckpointFromXYZ(preCrashXYZ, "main")
	if err != nil {
		t.Fatalf("load pre-crash checkpoint: %v", err)
	}
	if _, _, err := StepDurable(restored, 5, policy); err != nil {
		t.Fatalf("run 2 resume: %v", err)
	}
	if execCount != 1 {
		t.Fatalf("duplicate external side effect after crash! execCount=%d, want 1", execCount)
	}
	if restored.FinalOutput != "rcpt-1" {
		t.Fatalf("expected replayed receipt rcpt-1, got %q", restored.FinalOutput)
	}
}

func TestCoWLayerDetectsParentDivergenceConflictSinceFork(t *testing.T) {
	store := NewContentBlobStore()
	base := NewBaseCoWLayer("main", store)
	base.Write("doc.txt", []byte("v1"))

	a := base.ForkZeroCopy("agent-a", "alice")
	b := base.ForkZeroCopy("agent-b", "bob")

	// Main advances v1 -> v2 after the fork!
	base.Write("doc.txt", []byte("v2"))
	// Agent A edits the same path to vA while Agent B is silent.
	a.Write("doc.txt", []byte("vA"))

	res := MergeParallelBranches(base, a, b, "carol")
	if res.Merged || len(res.ConflictPaths) != 1 || res.ConflictPaths[0] != "doc.txt" {
		t.Fatalf("expected parent-vs-branch conflict on doc.txt, got %+v", res)
	}
	got, _, ok := base.Read("doc.txt")
	if !ok || string(got) != "v2" {
		t.Fatalf("base doc.txt must remain intact at v2, got %q", string(got))
	}
}
