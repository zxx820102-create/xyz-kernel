package kernel

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDurableRuntimePauseInAgentAResumeInAgentBWithRevocationGuard(t *testing.T) {
	src := `
		PUSH 10
		PUSH 32
		ADD
		X.PUT partial_sum
		EXT.CALL net:read|idem-fetch-1|cosmic-paper
		X.PUT paper_receipt
		EXT.CALL net:write|idem-publish-2|draft-v1
		X.GET partial_sum
		PUSH 42
		Z.ASSERT_EQ
		X.GET partial_sum
		Y.HASH
		HALT
	`
	extCalls := 0
	execFn := func(perm, idemKey, payload string) (string, error) {
		extCalls++
		return "OK:" + perm + ":" + payload, nil
	}

	// 1. Agent A runs the first 5 instructions (including EXT.CALL idem-fetch-1) and PAUSES mid-task!
	cpA := NewDurableCheckpoint("research-task-001", src)
	stepsA, paused, err := StepDurable(cpA, 5, RuntimePolicy{
		AllowedPerms: map[string]bool{"net:read": true, "net:write": true},
		ExternalExec: execFn,
	})
	if err != nil || !paused || stepsA != 5 || cpA.IP != 5 || extCalls != 1 {
		t.Fatalf("Agent A pause failed: steps=%d paused=%v ip=%d extCalls=%d err=%v", stepsA, paused, cpA.IP, extCalls, err)
	}

	// 2. Serialize Agent A's live paused VM state directly into a universal .xyz v2.0 file!
	xyzPath := filepath.Join(t.TempDir(), "living_task.xyz")
	if _, err := SaveCheckpointToXYZ(xyzPath, "agent-A", "agent-A", cpA); err != nil {
		t.Fatalf("save checkpoint to .xyz: %v", err)
	}

	// 3. Agent B loads the .xyz file in a brand-new context (measuring Time-to-Resume!)
	tResume := time.Now()
	cpB, err := LoadCheckpointFromXYZ(xyzPath, "agent-A")
	resumeDur := time.Since(tResume)
	if err != nil || cpB.IP != 5 {
		t.Fatalf("Agent B load failed: ip=%d err=%v", cpB.IP, err)
	}

	// 4. SECURITY TEST: Suppose "net:write" was REVOKED after Agent A paused!
	//    Resuming with revoked net:write MUST fail closed (cannot resurrect permission via old snapshot!).
	_, _, revErr := StepDurable(cpB, 20, RuntimePolicy{
		AllowedPerms: map[string]bool{"net:read": true, "net:write": false},
		ExternalExec: execFn,
	})
	if revErr == nil {
		t.Fatalf("CRITICAL: revoked permission net:write was resurrected from snapshot!")
	}

	// 5. Now grant net:write explicitly and let Agent B finish from exact paused IP (0 re-execution of steps 0..4!)
	stepsB, pausedB, err := StepDurable(cpB, 20, RuntimePolicy{
		AllowedPerms: map[string]bool{"net:read": true, "net:write": true},
		ExternalExec: execFn,
	})
	if err != nil || pausedB || !cpB.Completed {
		t.Fatalf("Agent B finish failed: steps=%d paused=%v completed=%v err=%v", stepsB, pausedB, cpB.Completed, err)
	}
	// Total external calls MUST be strictly 2 (idem-fetch-1 NEVER double-fired!)
	if extCalls != 2 {
		t.Fatalf("CRITICAL: idempotency broken! want 2 ext calls, got %d", extCalls)
	}

	t.Logf("LIVING DURABLE RUNTIME (.xyz v2.0): AgentA paused@IP=5 -> saved .xyz -> AgentB TimeToResume=%v | revoked_perm=BLOCKED | 0_duplicate_side_effects (extCalls=%d) | final_hash=%s",
		resumeDur, extCalls, cpB.FinalOutput[:16])
}
