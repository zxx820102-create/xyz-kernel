package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// DurableCheckpoint captures the complete, portable, resumable execution state of an XYZ-Lang
// agent (absorbing Psychoscript's pausable bytecode runtime + Temporal's durable event log):
//   - Can be serialized directly inside a universal .xyz v2.0 file on Mac, paused mid-task,
//     transferred to another agent/model/device, and resumed from the EXACT next instruction!
//   - IdemReceipts guarantee external side effects NEVER execute twice on crash/replay.
//   - Security invariant: permissions are NEVER blindly restored from a snapshot; resuming
//     ALWAYS re-checks the caller's live RevokedPerms / GrantedPerms!
type DurableCheckpoint struct {
	TaskID       string            `json:"task_id"`
	CodeSHA      string            `json:"code_sha"`
	Source       string            `json:"source"`
	IP           int               `json:"ip"` // exact next instruction to resume from
	Stack        []string          `json:"stack"`
	XStore       map[string]string `json:"x_store"`
	FuelUsed     int               `json:"fuel_used"`
	Completed    bool              `json:"completed"`
	FinalOutput  string            `json:"final_output,omitempty"`
	IdemReceipts map[string]string `json:"idem_receipts"` // idem_key -> cached result (0 duplicate side effects!)
	EventLog     []string          `json:"event_log"`
	StateDigest  string            `json:"state_digest"`
}

// RuntimePolicy defines live authorization on the resuming host (re-verified on EVERY resume!).
type RuntimePolicy struct {
	AllowedPerms  map[string]bool
	ExternalExec  func(perm, idemKey, payload string) (string, error)
	LookupReceipt func(taskID, idemKey string) (receipt string, found bool)
	RecordReceipt func(taskID, idemKey, receipt string) error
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
	}{cp.TaskID, cp.CodeSHA, cp.IP, cp.Stack, cp.XStore, cp.IdemReceipts, cp.EventLog, cp.FuelUsed, cp.Completed, cp.FinalOutput})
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

// StepDurable executes up to `stepBudget` instructions starting from cp.IP (pausing cleanly
// when stepBudget is reached so the checkpoint can be saved into a .xyz file and migrated!).
// Supports all XYZ-Lang ops PLUS:
//
//	EXT.CALL <perm>|<idemKey>|<payload> : executes an authorized, idempotent external action.
//	  - If idemKey is already in IdemReceipts, returns cached receipt with ZERO duplicate side effect!
//	  - Otherwise MUST pass live RuntimePolicy.AllowedPerms[perm] (cannot resurrect revoked perms!).
func execDurableExtCall(cp *DurableCheckpoint, arg string, policy RuntimePolicy) error {
	fields := strings.SplitN(arg, "|", 3)
	if len(fields) != 3 {
		return fmt.Errorf("ERR_BAD_EXT_CALL:%s", arg)
	}
	perm, idemKey, payload := fields[0], fields[1], fields[2]
	if cached, alreadyDone := cp.IdemReceipts[idemKey]; alreadyDone {
		cp.Stack = append(cp.Stack, cached)
		cp.EventLog = append(cp.EventLog, "IDEM_REPLAY:"+idemKey)
		return nil
	}
	if policy.LookupReceipt != nil {
		if persisted, found := policy.LookupReceipt(cp.TaskID, idemKey); found {
			cp.IdemReceipts[idemKey] = persisted
			cp.Stack = append(cp.Stack, persisted)
			cp.EventLog = append(cp.EventLog, "LEDGER_REPLAY:"+idemKey)
			return nil
		}
	}
	if !policy.AllowedPerms[perm] {
		return fmt.Errorf("ERR_PERMISSION_REVOKED_OR_DENIED:%s", perm)
	}
	if policy.ExternalExec == nil {
		return fmt.Errorf("ERR_NO_EXT_EXECUTOR")
	}
	res, exErr := policy.ExternalExec(perm, idemKey, payload)
	if exErr != nil {
		return exErr
	}
	if policy.RecordReceipt != nil {
		if rErr := policy.RecordReceipt(cp.TaskID, idemKey, res); rErr != nil {
			return fmt.Errorf("ERR_RECEIPT_PERSIST_RECONCILE_REQUIRED:%w", rErr)
		}
	}
	cp.IdemReceipts[idemKey] = res
	cp.Stack = append(cp.Stack, res)
	cp.EventLog = append(cp.EventLog, "EXT_EXEC:"+idemKey)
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
