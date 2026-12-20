package main

import (
	"encoding/json"
	"fmt"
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
		raw, err := os.ReadFile(args[4])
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
	default:
		fmt.Println("usage: xyz-hyper contract [check <seed|proof|claim|retention> <file.json> | retention <records.json>]")
		fmt.Println("  retention prints an advisory-only JSON plan; it never deletes or modifies files")
	}
}

func runContractRetention(path string, nowUnix int64) (contract.RetentionPlan, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return contract.RetentionPlan{}, err
	}
	var recs []contract.RetentionRecord
	if err := json.Unmarshal(raw, &recs); err != nil {
		return contract.RetentionPlan{}, err
	}
	return contract.EvaluateRetention(recs, nowUnix)
}
