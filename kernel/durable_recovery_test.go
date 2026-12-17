package kernel

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestReceiptFailureStopsBlindRetry(t *testing.T) {
	cp := NewDurableCheckpoint("task", "EXT.CALL send|id|payload\nHALT")
	calls := 0
	p := RuntimePolicy{
		AllowedPerms:  map[string]bool{"send": true},
		ExternalExec:  func(_, _, _ string) (string, error) { calls++; return "receipt", nil },
		RecordReceipt: func(_, _, _ string) error { return errors.New("record failed") },
	}
	if _, _, err := StepDurable(cp, 1, p); err == nil {
		t.Fatal("expected error")
	}
	path := filepath.Join(t.TempDir(), "uncertain.xyz")
	if _, err := SaveCheckpointToXYZ(path, "main", "A", cp); err != nil {
		t.Fatal(err)
	}
	restored, err := LoadCheckpointFromXYZ(path, "main")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := StepDurable(restored, 1, p); err == nil || calls != 1 || restored.IP != 0 {
		t.Fatalf("replayed uncertain action: calls=%d err=%v", calls, err)
	}
	p.LookupReceipt = func(id, key string) (string, bool) { return "receipt", id == "task" && key == "id" }
	if _, _, err := StepDurable(restored, 2, p); err != nil || calls != 1 || restored.FinalOutput != "receipt" {
		t.Fatalf("failed reconciliation: calls=%d err=%v", calls, err)
	}
}

func TestReceiverRecoveryFromPreDispatchSnapshot(t *testing.T) {
	const source = "EXT.CALL send|id|payload\nHALT"
	cp := NewDurableCheckpoint("task", source)
	// Captured from e40f7eb before adding the optional pending field.
	if cp.StateDigest != "5fe6a2db0f888c9e0636eaff6aca4c83826deca3bece304a1df40eb679aa316b" {
		t.Fatalf("legacy digest changed: %s", cp.StateDigest)
	}
	path := filepath.Join(t.TempDir(), "before.xyz")
	if _, err := SaveCheckpointToXYZ(path, "main", "A", cp); err != nil {
		t.Fatal(err)
	}

	// Synthetic receiver. In this single-threaded test each map insertion
	// represents one atomic effect + receipt, independent of sender memory.
	type record struct{ hash, receipt string }
	records := make(map[string]record)
	attempts, secondaryWrites := 0, 0
	lost, conflict := errors.New("lost acknowledgement"), errors.New("request mismatch")
	p := RuntimePolicy{
		AllowedPerms: map[string]bool{"send": true, "archive": true},
		ExecuteOnce: func(op ExternalOperation) (string, error) {
			attempts++
			if prior, ok := records[op.ID]; ok {
				if prior.hash != op.RequestHash {
					return "", conflict
				}
				return prior.receipt, nil
			}
			records[op.ID] = record{op.RequestHash, "confirmed"}
			if attempts == 1 {
				return "", lost
			}
			return "confirmed", nil
		},
		LookupReceipt: func(_, _ string) (string, bool) { t.Fatal("unbound ledger bypass"); return "", false },
		ExternalExec:  func(_, _, _ string) (string, error) { t.Fatal("legacy dispatch"); return "", nil },
		RecordReceipt: func(_, _, _ string) error { secondaryWrites++; return nil },
	}
	if _, _, err := StepDurable(cp, 2, p); !errors.Is(err, lost) || !errors.Is(err, ErrExternalOutcomeUnknown) || cp.Pending == nil || cp.IP != 0 || secondaryWrites != 0 {
		t.Fatalf("lost ACK: cp=%+v err=%v", cp, err)
	}
	legacy := p
	legacy.ExecuteOnce = nil
	if _, _, err := StepDurable(cp, 2, legacy); !errors.Is(err, ErrExternalOutcomeUnknown) {
		t.Fatal("pending operation was downgraded")
	}
	// Discard all sender state, including Pending. Only the earlier checkpoint survives.
	cp, err := LoadCheckpointFromXYZ(path, "main")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = StepDurable(cp, 2, p); err != nil || !cp.Completed || cp.FinalOutput != "confirmed" || cp.Pending != nil || secondaryWrites != 1 || attempts != 2 || len(records) != 1 {
		t.Fatalf("recovery: cp=%+v attempts=%d records=%d err=%v", cp, attempts, len(records), err)
	}
	t.Logf("after simulated lost ACK and old snapshot: attempts=%d receiver effects=%d secondary writes=%d", attempts, len(records), secondaryWrites)
	for _, different := range []string{"send|id|different", "archive|id|payload"} {
		other := NewDurableCheckpoint("task", "EXT.CALL "+different)
		if _, _, err := StepDurable(other, 1, p); !errors.Is(err, conflict) || len(records) != 1 {
			t.Fatalf("key reuse: %s, err=%v", different, err)
		}
	}
	independent := NewDurableCheckpoint("task2", source)
	if _, _, err := StepDurable(independent, 2, p); err != nil || len(records) != 2 {
		t.Fatalf("task isolation: %v", err)
	}
}

func TestReceiptReplayRequiresLivePermission(t *testing.T) {
	cp := NewDurableCheckpoint("task", "EXT.CALL send|id|payload")
	p := RuntimePolicy{LookupReceipt: func(_, _ string) (string, bool) { t.Fatal("lookup while revoked"); return "", false }}
	for _, cached := range []bool{false, true} {
		if cached {
			cp.IdemReceipts["id"] = "receipt"
		}
		if _, _, err := StepDurable(cp, 1, p); err == nil || cp.IP != 0 || len(cp.Stack) != 0 {
			t.Fatalf("revoked replay: %v", err)
		}
	}
}
