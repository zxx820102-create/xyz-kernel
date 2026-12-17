package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// DurableCheckpoint captures portable execution state. Receipts in a checkpoint
// cannot protect an older snapshot if the process died after dispatch. Use a
// receiver that durably deduplicates operations across all retries (ExecuteOnce).
type DurableCheckpoint struct {
	TaskID       string               `json:"task_id"`
	CodeSHA      string               `json:"code_sha"`
	Source       string               `json:"source"`
	IP           int                  `json:"ip"` // exact next instruction to resume from
	Stack        []string             `json:"stack"`
	XStore       map[string]string    `json:"x_store"`
	FuelUsed     int                  `json:"fuel_used"`
	Completed    bool                 `json:"completed"`
	FinalOutput  string               `json:"final_output,omitempty"`
	IdemReceipts map[string]string    `json:"idem_receipts"` // legacy cache scoped to this task
	EventLog     []string             `json:"event_log"`
	StateDigest  string               `json:"state_digest"`
	Pending      *PendingExternalCall `json:"pending_external_call,omitempty"`
}

// ErrExternalOutcomeUnknown means the instruction must not advance until
// the receiver confirms the original result. Preserve the current checkpoint.
var ErrExternalOutcomeUnknown = errors.New("ERR_EXTERNAL_OUTCOME_UNKNOWN")

type PendingExternalCall struct {
	ID          string `json:"id"`
	RequestHash string `json:"request_hash"`
	Receiver    bool   `json:"receiver"`
}

// ExternalOperation.ID is stable for a (TaskID, IdemKey) pair. The host
// must scope task IDs to its trusted tenant and keep the same receiver
// throughout the task, including recovery from older snapshots.
type ExternalOperation struct {
	ID, RequestHash                      string
	TaskID, IdemKey, Permission, Payload string
}

// RuntimePolicy defines live authorization on the resuming host (re-verified on EVERY resume!).
type RuntimePolicy struct {
	AllowedPerms map[string]bool
	// Legacy callbacks require unique keys per immutable request. They
	// cannot close the gap between execution and a separate ledger write.
	ExternalExec  func(perm, idemKey, payload string) (string, error)
	LookupReceipt func(taskID, idemKey string) (receipt string, found bool)
	RecordReceipt func(taskID, idemKey, receipt string) error
	// ExecuteOnce takes precedence over ExternalExec and unbound caches.
	// The receiver must durably commit the effect and receipt atomically
	// by ID, reject a changed RequestHash, and return the same receipt on
	// replay. Retain records for the entire snapshot replay horizon.
	// If set, RecordReceipt is an optional, idempotent secondary write.
	ExecuteOnce func(ExternalOperation) (string, error)
}

func computeCheckpointDigest(cp *DurableCheckpoint) string {
	raw, _ := json.Marshal(struct {
		TaskID       string
		CodeSHA      string
		IP           int
		Stack        []string
		XStore       map[string]string
		IdemReceipts map[string]string
		EventLog     []string
		FuelUsed     int
		Completed    bool
		FinalOutput  string
		Pending      *PendingExternalCall `json:",omitempty"`
	}{cp.TaskID, cp.CodeSHA, cp.IP, cp.Stack, cp.XStore, cp.IdemReceipts, cp.EventLog, cp.FuelUsed, cp.Completed, cp.FinalOutput, cp.Pending})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// NewDurableCheckpoint initializes a fresh pausable task from XYZ-Lang source.
func NewDurableCheckpoint(taskID, source string) *DurableCheckpoint {
	prog := CompileXYZLang(source)
	cp := &DurableCheckpoint{
		TaskID:       taskID,
		CodeSHA:      prog.CodeSHA,
		Source:       prog.Source,
		IP:           0,
		Stack:        []string{},
		XStore:       make(map[string]string),
		IdemReceipts: make(map[string]string),
		EventLog:     []string{"INIT:" + taskID},
	}
	cp.StateDigest = computeCheckpointDigest(cp)
	return cp
}

func externalDigest(domain, a, b string) string {
	h := sha256.New()
	writeLP(h, domain)
	writeLP(h, a)
	writeLP(h, b)
	return hex.EncodeToString(h.Sum(nil))
}

func (cp *DurableCheckpoint) acceptReceipt(key, result, event string) {
	cp.Pending = nil
	cp.IdemReceipts[key] = result
	cp.Stack = append(cp.Stack, result)
	cp.EventLog = append(cp.EventLog, event+key)
}

func replayLegacyReceipt(cp *DurableCheckpoint, key string, policy RuntimePolicy) bool {
	if result, ok := cp.IdemReceipts[key]; ok && cp.Pending == nil {
		cp.acceptReceipt(key, result, "IDEM_REPLAY:")
		return true
	}
	if policy.LookupReceipt != nil {
		if result, ok := policy.LookupReceipt(cp.TaskID, key); ok {
			cp.acceptReceipt(key, result, "LEDGER_REPLAY:")
			return true
		}
	}
	return false
}

func execDurableExtCall(cp *DurableCheckpoint, arg string, policy RuntimePolicy) error {
	fields := strings.SplitN(arg, "|", 3)
	if len(fields) != 3 || cp.TaskID == "" || fields[0] == "" || fields[1] == "" || cp.IdemReceipts == nil {
		return fmt.Errorf("ERR_BAD_EXT_CALL")
	}
	perm, key, payload := fields[0], fields[1], fields[2]
	if !policy.AllowedPerms[perm] {
		return fmt.Errorf("ERR_PERMISSION_REVOKED_OR_DENIED:%s", perm)
	}
	op := ExternalOperation{
		ID:          externalDigest("xyz-operation-v1", cp.TaskID, key),
		RequestHash: externalDigest("xyz-request-v1", perm, payload),
		TaskID:      cp.TaskID, IdemKey: key, Permission: perm, Payload: payload,
	}
	pending := PendingExternalCall{ID: op.ID, RequestHash: op.RequestHash, Receiver: policy.ExecuteOnce != nil}
	if cp.Pending != nil && *cp.Pending != pending {
		return ErrExternalOutcomeUnknown
	}
	if !pending.Receiver {
		if replayLegacyReceipt(cp, key, policy) {
			return nil
		}
		if cp.Pending != nil {
			return ErrExternalOutcomeUnknown
		}
		if policy.ExternalExec == nil {
			return fmt.Errorf("ERR_NO_EXT_EXECUTOR")
		}
	}
	cp.Pending = &pending
	return dispatchExternal(cp, op, policy)
}

func dispatchExternal(cp *DurableCheckpoint, op ExternalOperation, policy RuntimePolicy) error {
	var result string
	var err error
	if policy.ExecuteOnce != nil {
		result, err = policy.ExecuteOnce(op)
	} else {
		result, err = policy.ExternalExec(op.Permission, op.IdemKey, op.Payload)
	}
	if err != nil {
		return fmt.Errorf("%w:%w", ErrExternalOutcomeUnknown, err)
	}
	if policy.RecordReceipt != nil {
		if err := policy.RecordReceipt(op.TaskID, op.IdemKey, result); err != nil {
			return fmt.Errorf("ERR_RECEIPT_PERSIST_RECONCILE_REQUIRED:%w:%w", ErrExternalOutcomeUnknown, err)
		}
	}
	cp.acceptReceipt(op.IdemKey, result, "EXT_EXEC:")
	return nil
}

// StepDurable executes up to `stepBudget` instructions on `cp`, pausing cleanly when budget hits 0.
func StepDurable(cp *DurableCheckpoint, stepBudget int, policy RuntimePolicy) (stepsRun int, paused bool, err error) {
	if cp == nil || stepBudget <= 0 {
		return 0, false, fmt.Errorf("ERR_INVALID_DURABLE_ARGS")
	}
	if cp.Completed {
		return 0, false, nil
	}
	prog := CompileXYZLang(cp.Source)
	if prog.CodeSHA != cp.CodeSHA {
		return 0, false, fmt.Errorf("ERR_CHECKPOINT_CODE_TAMPERED")
	}

	for cp.IP < len(prog.Ops) {
		if stepsRun >= stepBudget {
			cp.EventLog = append(cp.EventLog, fmt.Sprintf("PAUSED@IP=%d", cp.IP))
			cp.StateDigest = computeCheckpointDigest(cp)
			return stepsRun, true, nil
		}
		opLine := prog.Ops[cp.IP]
		parts := strings.SplitN(opLine, " ", 2)
		op := strings.ToUpper(parts[0])
		arg := ""
		if len(parts) == 2 {
			arg = strings.TrimSpace(parts[1])
		}

		if handled, opErr := execXYZCoreOp(op, arg, &cp.Stack, cp.XStore); handled {
			if opErr != nil {
				return stepsRun, false, opErr
			}
		} else if op == "EXT.CALL" {
			if extErr := execDurableExtCall(cp, arg, policy); extErr != nil {
				cp.StateDigest = computeCheckpointDigest(cp)
				return stepsRun, false, extErr
			}
		} else if op == "HALT" {
			cp.IP++
			cp.FuelUsed++
			stepsRun++
			cp.Completed = true
			if len(cp.Stack) > 0 {
				cp.FinalOutput = cp.Stack[len(cp.Stack)-1]
			}
			cp.EventLog = append(cp.EventLog, "COMPLETED")
			cp.StateDigest = computeCheckpointDigest(cp)
			return stepsRun, false, nil
		} else {
			return stepsRun, false, fmt.Errorf("ERR_UNKNOWN_OP:%s", op)
		}

		cp.IP++
		cp.FuelUsed++
		stepsRun++
	}

	cp.Completed = true
	if len(cp.Stack) > 0 {
		cp.FinalOutput = cp.Stack[len(cp.Stack)-1]
	}
	cp.StateDigest = computeCheckpointDigest(cp)
	return stepsRun, false, nil
}

// SaveCheckpointToXYZ persists a paused DurableCheckpoint inside a universal v2.0 .xyz file.
func SaveCheckpointToXYZ(xyzPath, branchName, author string, cp *DurableCheckpoint) (PortableCapsule, error) {
	b, err := json.Marshal(cp)
	if err != nil {
		return PortableCapsule{}, err
	}
	store := NewContentBlobStore()
	layer := NewBaseCoWLayer(branchName, store)
	layer.Author = author
	layer.Write("runtime/checkpoint.json", b)
	return ExportCoWToCapsule(xyzPath, []*CoWLayer{layer}, store)
}

// LoadCheckpointFromXYZ verifies a .xyz v2.0 file and restores the exact paused DurableCheckpoint.
func LoadCheckpointFromXYZ(xyzPath, branchName string) (*DurableCheckpoint, error) {
	_, _, layers, err := ImportAndVerifyCapsule(xyzPath)
	if err != nil {
		return nil, err
	}
	l, ok := layers[branchName]
	if !ok {
		return nil, fmt.Errorf("ERR_BRANCH_NOT_FOUND:%s", branchName)
	}
	raw, _, found := l.Read("runtime/checkpoint.json")
	if !found {
		return nil, fmt.Errorf("ERR_NO_CHECKPOINT_IN_XYZ")
	}
	var cp DurableCheckpoint
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nil, err
	}
	if computeCheckpointDigest(&cp) != cp.StateDigest {
		return nil, fmt.Errorf("ERR_CHECKPOINT_DIGEST_MISMATCH")
	}
	return &cp, nil
}
