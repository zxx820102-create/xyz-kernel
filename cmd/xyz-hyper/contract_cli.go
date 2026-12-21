package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/zxx820102-create/xyz-kernel/kernel/contract"
)

func cmdContract(args []string) {
	sub := argOr(args, 2, "help")
	switch sub {
	case "check":
		if len(args) < 5 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper contract check <seed|proof|claim|retention> <file.json>")
			os.Exit(1)
		}
		raw, err := readContractFile(args[4])
		if err != nil {
			fmt.Fprintf(os.Stderr, "contract check read: %v\n", err)
			os.Exit(1)
		}
		sha, err := contract.ValidateBytes(args[3], raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "contract check: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("PASS kind=%s sha256=%s\n", args[3], sha)
	// Advisory-only planner: prints JSON recommendations without modifying or deleting files.
	case "retention":
		if len(args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper contract retention <records.json>")
			os.Exit(1)
		}
		plan, err := runContractRetention(args[3], time.Now().Unix())
		if err != nil {
			fmt.Fprintf(os.Stderr, "contract retention: %v\n", err)
			os.Exit(1)
		}
		out, _ := json.Marshal(plan)
		fmt.Println(string(out))
	case "continuity":
		if len(args) < 4 {
			fmt.Fprintln(os.Stderr, "usage: xyz-hyper contract continuity <handoff.json>")
			os.Exit(1)
		}
		verdict, err := runContractContinuity(args[3])
		if err != nil {
			fmt.Fprintf(os.Stderr, "contract continuity: %v\n", err)
			os.Exit(1)
		}
		out, _ := json.Marshal(verdict)
		fmt.Println(string(out))
	default:
		fmt.Println("usage: xyz-hyper contract [check <seed|proof|claim|retention> <file.json> | retention <records.json> | continuity <handoff.json>]")
		fmt.Println("  retention/continuity print advisory-only JSON; they never delete or modify files")
	}
}

func runContractContinuity(path string) (contract.ContinuityVerdict, error) {
	raw, err := readContractFile(path)
	if err != nil {
		return contract.ContinuityVerdict{}, err
	}
	req, err := contract.ParseContinuityRequest(raw)
	if err != nil {
		return contract.ContinuityVerdict{}, err
	}
	return contract.ResolveContinuity(req)
}

func runContractRetention(path string, nowUnix int64) (contract.RetentionPlan, error) {
	raw, err := readContractFile(path)
	if err != nil {
		return contract.RetentionPlan{}, err
	}
	recs, err := contract.ParseRetentionRecords(raw)
	if err != nil {
		return contract.RetentionPlan{}, err
	}
	return contract.EvaluateRetention(recs, nowUnix)
}

// readContractFile reads at most contract.MaxBytes+1 bytes, so an oversized
// file is rejected by the contract size check without being read in full.
func readContractFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, contract.MaxBytes+1))
}
