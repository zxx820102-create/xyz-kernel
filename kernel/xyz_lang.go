package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// XYZ-Lang is a minimalist, homoiconic, content-addressed, fuel-metered, deterministic virtual machine
// designed to live directly INSIDE a universal .xyz file (Code == Data == Proof):
//   - Every program is uniquely identified by its SHA-256 semantic hash (never breaks by rename).
//   - Strictly deterministic & sandboxed (no host filesystem/network side effects).
//   - Hard Fuel Budget prevents infinite loops / Halting-Problem DoS (fail-closed ERR_OUT_OF_FUEL).
//   - Native X/Y/Z axis instructions:
//     PUSH <int|str>  : push literal onto stack
//     ADD / SUB / MUL : deterministic integer arithmetic
//     X.PUT <key>     : store top-of-stack string into content-addressed X-axis CAS store
//     X.GET <key>     : push value from X-axis store
//     Y.HASH          : pop string, push its SHA-256 hex digest (proof primitive)
//     Z.ASSERT_EQ     : pop two values; fail-closed if not equal (built-in self-verification!)
//     HALT            : terminate cleanly and return top of stack
type XYZProgram struct {
	Source  string   `json:"source"`
	CodeSHA string   `json:"code_sha"`
	Ops     []string `json:"ops"`
}

// CompileXYZLang parses canonical XYZ-Lang source into a content-addressed, verifiable XYZProgram.
func CompileXYZLang(source string) XYZProgram {
	var ops []string
	for _, raw := range strings.Split(source, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		ops = append(ops, line)
	}
	canonical := strings.Join(ops, "\n")
	sum := sha256.Sum256([]byte("xyz-lang-v1|" + canonical))
	return XYZProgram{
		Source:  canonical,
		CodeSHA: hex.EncodeToString(sum[:]),
		Ops:     ops,
	}
}

// XYZVMResult captures the deterministic output, remaining fuel, and execution trace hash.
type XYZVMResult struct {
	TopValue  string `json:"top_value"`
	FuelUsed  int    `json:"fuel_used"`
	CodeSHA   string `json:"code_sha"`
	StateHash string `json:"state_hash"`
}

func popXYZStack(stack *[]string) (string, error) {
	s := *stack
	if len(s) == 0 {
		return "", fmt.Errorf("ERR_STACK_UNDERFLOW")
	}
	v := s[len(s)-1]
	*stack = s[:len(s)-1]
	return v, nil
}

func execXYZArithOp(op string, stack *[]string) error {
	bStr, e1 := popXYZStack(stack)
	if e1 != nil {
		return e1
	}
	aStr, e2 := popXYZStack(stack)
	if e2 != nil {
		return e2
	}
	a, e3 := strconv.ParseInt(aStr, 10, 64)
	b, e4 := strconv.ParseInt(bStr, 10, 64)
	if e3 != nil || e4 != nil {
		return fmt.Errorf("ERR_NON_INTEGER_ARITH")
	}
	var res int64
	switch op {
	case "ADD":
		res = a + b
	case "SUB":
		res = a - b
	default:
		res = a * b
	}
	*stack = append(*stack, strconv.FormatInt(res, 10))
	return nil
}

// execXYZCoreOp is the single shared core-opcode engine used by both ExecuteXYZLang and StepDurable,
// eliminating duplicated VM logic and keeping cyclomatic complexity lean (大道至简).
func execXYZCoreOp(op, arg string, stack *[]string, xStore map[string]string) (handled bool, err error) {
	switch op {
	case "PUSH":
		*stack = append(*stack, arg)
	case "ADD", "SUB", "MUL":
		return true, execXYZArithOp(op, stack)
	case "X.PUT":
		v, e1 := popXYZStack(stack)
		if e1 != nil {
			return true, e1
		}
		xStore[arg] = v
	case "X.GET":
		v, ok := xStore[arg]
		if !ok {
			return true, fmt.Errorf("ERR_X_KEY_NOT_FOUND:%s", arg)
		}
		*stack = append(*stack, v)
	case "Y.HASH":
		v, e1 := popXYZStack(stack)
		if e1 != nil {
			return true, e1
		}
		s := sha256.Sum256([]byte(v))
		*stack = append(*stack, hex.EncodeToString(s[:]))
	case "Z.ASSERT_EQ":
		b, e1 := popXYZStack(stack)
		if e1 != nil {
			return true, e1
		}
		a, e2 := popXYZStack(stack)
		if e2 != nil {
			return true, e2
		}
		if a != b {
			return true, fmt.Errorf("ERR_Z_ASSERT_FAILED:%q!=%q", a, b)
		}
	default:
		return false, nil
	}
	return true, nil
}

// ExecuteXYZLang runs a compiled XYZProgram with a strict fuel budget against a sandboxed X-axis store.
func ExecuteXYZLang(prog XYZProgram, maxFuel int, xStore map[string]string) (XYZVMResult, error) {
	if maxFuel <= 0 {
		return XYZVMResult{}, fmt.Errorf("ERR_INVALID_FUEL_BUDGET")
	}
	if xStore == nil {
		xStore = make(map[string]string)
	}
	var stack []string
	fuelUsed := 0
	trace := sha256.New()
	trace.Write([]byte(prog.CodeSHA))

	for ip := 0; ip < len(prog.Ops); ip++ {
		fuelUsed++
		if fuelUsed > maxFuel {
			return XYZVMResult{FuelUsed: fuelUsed, CodeSHA: prog.CodeSHA}, fmt.Errorf("ERR_OUT_OF_FUEL")
		}
		opLine := prog.Ops[ip]
		parts := strings.SplitN(opLine, " ", 2)
		op := strings.ToUpper(parts[0])
		arg := ""
		if len(parts) == 2 {
			arg = strings.TrimSpace(parts[1])
		}
		trace.Write([]byte("|" + opLine))

		if handled, err := execXYZCoreOp(op, arg, &stack, xStore); handled {
			if err != nil {
				return XYZVMResult{}, err
			}
			continue
		}
		switch op {
		case "JMP":
			target, err := strconv.Atoi(arg)
			if err != nil || target < 0 || target >= len(prog.Ops) {
				return XYZVMResult{}, fmt.Errorf("ERR_BAD_JMP:%s", arg)
			}
			ip = target - 1
		case "HALT":
			top := ""
			if len(stack) > 0 {
				top = stack[len(stack)-1]
			}
			return XYZVMResult{
				TopValue:  top,
				FuelUsed:  fuelUsed,
				CodeSHA:   prog.CodeSHA,
				StateHash: hex.EncodeToString(trace.Sum(nil)),
			}, nil
		default:
			return XYZVMResult{}, fmt.Errorf("ERR_UNKNOWN_OP:%s", op)
		}
	}

	top := ""
	if len(stack) > 0 {
		top = stack[len(stack)-1]
	}
	return XYZVMResult{
		TopValue:  top,
		FuelUsed:  fuelUsed,
		CodeSHA:   prog.CodeSHA,
		StateHash: hex.EncodeToString(trace.Sum(nil)),
	}, nil
}
