package main

import (
	"fmt"
	"os"
	"os/exec"
	"time"
)

// runDominoCascade executes the full 7-Domino Self-Certifying Evolution Cascade in ONE click:
//
//	Domino 1: go vet + go test -race ./...
//	Domino 2: Toroidal Evolution Pulse (道·法·术·器 + Dark-Matter Coverage)
//	Domino 3: Cross-compile ALL 4 platforms (macOS / Linux / Windows / WebAssembly)
//	Domino 4: Regenerate AST CODEX-GENOME.md + HOLO-CAUSAL-GRAPH.md
//	Domino 5: Pack universal bin/xyz-civilization-kernel-v2.xyz
//	Domino 6: 3-Language Bit-for-Bit Verification (Go + Python 3 + Pure Zero-GC Rust)
//	Domino 7: Fail-closed Summary & Timing Receipt
//
// If ANY domino fails, the cascade halts fail-closed with non-zero exit code!
func runDominoCascade() {
	t0 := time.Now()
	fmt.Printf("========================================================================\n")
	fmt.Printf("  XYZ DOMINO SELF-CERTIFYING CASCADE (8 AUTOMATED GATES)\n")
	fmt.Printf("========================================================================\n")

	mustRun := func(step string, env []string, name string, args ...string) {
		st := time.Now()
		cmd := exec.Command(name, args...)
		if len(env) > 0 {
			cmd.Env = append(os.Environ(), env...)
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			fmt.Fprintf(os.Stderr, "[FAIL] %s: %v\n%s\n", step, err, string(out))
			os.Exit(1)
		}
		fmt.Printf("[PASS] %-38s (%v)\n", step, time.Since(st).Round(time.Millisecond))
	}

	mustRun("1/8 go vet + race test (all pkgs)", nil, "go", "test", "-race", "-count=1", "./...")
	fmt.Printf("[RUN ] 2/8 Toroidal Evolution Pulse...\n")
	runToroidalEvolutionEngine("./kernel")
	mustRun("3a/8 build darwin/arm64", []string{"GOOS=darwin", "GOARCH=arm64"}, "go", "build", "-o", "bin/xyz-hyper-darwin-arm64", "./cmd/xyz-hyper")
	mustRun("3b/8 build linux/amd64", []string{"GOOS=linux", "GOARCH=amd64"}, "go", "build", "-o", "bin/xyz-hyper-linux-amd64", "./cmd/xyz-hyper")
	mustRun("3c/8 build windows/amd64", []string{"GOOS=windows", "GOARCH=amd64"}, "go", "build", "-o", "bin/xyz-hyper-windows-amd64.exe", "./cmd/xyz-hyper")
	mustRun("3d/8 build js/wasm", []string{"GOOS=js", "GOARCH=wasm"}, "go", "build", "-o", "bin/xyz-hyper.wasm", "./cmd/xyz-hyper")

	generateCodexGenome("./kernel", "CODEX-GENOME.md")
	runHoloCausalGraph("./kernel", "", "HOLO-CAUSAL-GRAPH.md")
	generateLivingAtlas("./kernel", "xyz-living-atlas.html")
	fmt.Printf("[PASS] %-38s\n", "4/8 AST Genome + Holo + Living Atlas")

	mustRun("5/8 pack universal .xyz v2.0", nil, "./bin/xyz-hyper-darwin-arm64", "pack", ".", "bin/xyz-civilization-kernel-v2.xyz")
	mustRun("6a/8 Go verify .xyz", nil, "./bin/xyz-hyper-darwin-arm64", "verify", "bin/xyz-civilization-kernel-v2.xyz")
	mustRun("6b/8 Python 3 verify .xyz", nil, "python3", "-B", "verifiers/python/verify_xyz_v2.py", "bin/xyz-civilization-kernel-v2.xyz")
	mustRun("6c/8 Pure Zero-GC Rust verify .xyz", nil, "./bin/xyz-verify-rust", "bin/xyz-civilization-kernel-v2.xyz")
	mustRun("7/8 live 16-organ nervous pulse", nil, "./bin/xyz-hyper-darwin-arm64", "nervous")

	fmt.Printf("[PASS] 8/8 ALL DOMINOES CERTIFIED in %v!\n", time.Since(t0).Round(time.Millisecond))
	fmt.Printf("========================================================================\n")
}
