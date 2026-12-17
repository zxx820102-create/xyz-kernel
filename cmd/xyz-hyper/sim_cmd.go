package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const simUsage = "usage: xyz-hyper sim sample [--seed N] [--n 12] [--json] [--root DIR]   (stratified sample of simulated people; every goal is a real thing to do)"

const simMaxN = 10000

// cmdSim is the `xyz-hyper sim ...` entry point.
func cmdSim(args []string) {
	os.Exit(runSim(args[2:], ".", os.Stdout, os.Stderr))
}

// runSim runs the sim subcommand and returns the process exit code.
func runSim(args []string, defaultRoot string, out, errw io.Writer) int {
	if len(args) == 0 || args[0] != "sample" {
		fmt.Fprintln(errw, simUsage)
		return 2
	}
	fs := flag.NewFlagSet("sim sample", flag.ContinueOnError)
	fs.SetOutput(errw)
	seed := fs.Int64("seed", 1, "fixed random seed")
	n := fs.Int("n", 12, "how many simulated people")
	asJSON := fs.Bool("json", false, "machine-readable output")
	root := fs.String("root", defaultRoot, "repo root holding sim/ and TASKS.json")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if *n < 1 || *n > simMaxN {
		fmt.Fprintf(errw, "--n must be between 1 and %d, got %d\n", simMaxN, *n)
		return 2
	}
	pop, err := loadSimPop(*root)
	if err != nil {
		fmt.Fprintln(errw, "sim:", err)
		return 1
	}
	people, err := SampleWave(*root, pop, *seed, *n)
	if err != nil {
		fmt.Fprintln(errw, "sim:", err)
		return 1
	}
	if *asJSON {
		return writeSimJSON(out, errw, *seed, people)
	}
	writeSimText(out, *seed, people)
	return 0
}

const simDisclaimer = "模拟：这些人是按人口分布抽出来的虚拟人，他们的话不算真人反馈；做的事是真的"

func writeSimJSON(out, errw io.Writer, seed int64, people []simPerson) int {
	doc := struct {
		Note   string      `json:"note"`
		Seed   int64       `json:"seed"`
		N      int         `json:"n"`
		People []simPerson `json:"people"`
	}{simDisclaimer, seed, len(people), people}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		fmt.Fprintln(errw, "sim:", err)
		return 1
	}
	fmt.Fprintf(out, "%s\n", b)
	return 0
}

func writeSimText(out io.Writer, seed int64, people []simPerson) {
	fmt.Fprintf(out, "模拟波 seed=%d n=%d｜%s\n", seed, len(people), simDisclaimer)
	for _, p := range people {
		fmt.Fprintf(out, "\n[%s] %s｜权重 %.6f（约代表 %d 人·模拟）\n", p.ID, p.Role, p.Weight, p.Represents)
		fmt.Fprintf(out, "  身份：%s·%s·母语%s·%s·%s·%s\n", p.AgeBand, p.Region, p.MotherTongue, p.Literacy, p.Device, p.Body)
		if p.Companion != "" {
			fmt.Fprintf(out, "  情景：%s\n", p.Companion)
		}
		fmt.Fprintf(out, "  限制：%s\n", p.Allowed)
		if len(p.Notes) > 0 {
			fmt.Fprintf(out, "  备注：%s\n", strings.Join(p.Notes, "；"))
		}
		fmt.Fprintf(out, "  目标：%s\n  依据：%s\n", p.Goal, p.GoalRef)
	}
}
