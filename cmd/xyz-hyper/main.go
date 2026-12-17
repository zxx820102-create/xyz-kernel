package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func argOr(args []string, idx int, fallback string) string {
	if len(args) > idx {
		return args[idx]
	}
	return fallback
}

func buildCommandTable() map[string]func([]string) {
	return map[string]func([]string){
		"chain":          cmdChain,
		"pack":           cmdPack,
		"git-seal":       cmdGitSeal,
		"git-unseal":     cmdGitUnseal,
		"verify":         cmdVerify,
		"unpack":         cmdUnpack,
		"branch":         cmdBranch,
		"pack-private":   cmdPackPrivate,
		"verify-private": cmdVerifyPrivate,
		"merge":          cmdMerge,
		"net-serve":      cmdNetServe,
		"net-send":       cmdNetSend,
		"evolve":         func([]string) { runEvolutionCompass() },
		"socks5":         func(a []string) { runLocalSOCKS5(argOr(a, 2, "127.0.0.1:10808")) },
		"map":            cmdMap,
		"genome":         func(a []string) { generateCodexGenome("./kernel", argOr(a, 2, "CODEX-GENOME.md")) },
		"heal": func(a []string) {
			cmdHeal(a)
		},
		"holo":    cmdHolo,
		"hotspot": cmdHotspot,
		"scan":    func([]string) { runFiveSpectrumHolographicScan() },
		"torus":   func([]string) { runToroidalEvolutionEngine("./kernel") },
		"domino":  func([]string) { runDominoCascade() },
		"nervous": func([]string) { runLiveNervousOrganism() },
		"atlas":   func([]string) { generateLivingAtlas("./kernel", "xyz-living-atlas.html") },
		"atlas-live": func(a []string) {
			a, lan := takeLanFlag(a)
			runLiveAtlasServer(argOr(a, 2, "127.0.0.1:8796"), lan)
		},
		"app":          cmdApp,
		"gate":         func([]string) { runGateCLI(".") },
		"change-class": cmdChangeClass,
		"next":         func(a []string) { runNextTaskCLI(".", a[2:]) },
		"onboard":      func(a []string) { runOnboard(".", len(a) >= 3 && a[2] == "--json") },
		"sig":          func(a []string) { runSigLookup("./kernel", argOr(a, 2, "")) },
		"jepa-replay":  cmdJEPAReplay,
		"recall":       cmdRecall,
		"doctor":       cmdDoctor,
		"workspace":    cmdWorkspace,
		"host-pulse":   cmdHostPulse,
		"sim":          cmdSim,
		"trial":        cmdTrial,
		"mark-done":    cmdMarkDone,
		"wall-pulse":   cmdWallPulse,
	}
}

func main() {
	if len(os.Args) >= 2 {
		cmd := os.Args[1]
		if cmd == "help" || cmd == "-h" || cmd == "--help" {
			printFriendlyHelp()
			return
		}
		if fn, ok := buildCommandTable()[cmd]; ok {
			fn(os.Args)
			return
		}
		fmt.Fprintf(os.Stderr, "Unknown command %q — nothing was broken! Try one of:\n", cmd)
		printFriendlyHelp()
		exe, _ := os.Executable()
		cwd, _ := os.Getwd()
		fmt.Fprint(os.Stderr, "\n"+unknownCommandHint(exe, cwd))
		os.Exit(2)
	}
	runHyperScorecard()
}

func printFriendlyHelp() {
	fmt.Println("XYZ-KERNEL — Safe Commands for Everyone (Humans & Any AI Model):")
	fmt.Println("  xyz-hyper chain       Read frozen COSMOS-TIME TSVs (chain help)")
	fmt.Println("  xyz-hyper next        Show exact 4-step recipe for the next open task")
	fmt.Println("  xyz-hyper onboard     Live repo health, counts, and open tasks (--json for machines)")
	fmt.Println("  xyz-hyper gate        Fail-closed check: 0 deps, 0 leaks, 0 doctor warnings, valid TASKS.json")
	fmt.Println("  xyz-hyper doctor      AST complexity & file-size check (--all includes cmd/)")
	fmt.Println("  xyz-hyper sig <word>  Sub-5ms Go function signature lookup")
	fmt.Println("  xyz-hyper recall <term>  Search the bundled chain sample or XYZ_CHAIN_TSV (literal, JSON results)")
	fmt.Println("  xyz-hyper app         Start the local Warm PWA (Wishes, Bounties, Guilds, DM); loopback only, token-protected (--lan + XYZ_APP_TOKEN to open to LAN)")
	fmt.Println("  xyz-hyper jepa-replay <observed|synthetic>  Score then learn from JSONL on stdin, offline (jepa-replay help)")
	fmt.Println("  xyz-hyper sim sample  Draw simulated people (fixed seed) with one real goal each")
	fmt.Println("  xyz-hyper trial       Blind A/B test of software/UI/text: register, assign, analyze, unblind (no medical trials)")
	fmt.Println("  xyz-hyper heal [addr] Start the local Healing Portal (default 127.0.0.1:8799)")
	fmt.Println("  xyz-hyper wall-pulse --ledger <tsv>  Read-only: count wishes with no real-person heart for 24h")
	fmt.Println("  xyz-hyper branch <file.xyz> <parent> <new> <author> [--forget <path>]...  Fork a branch; --forget whites out a path in the new branch only")
	fmt.Println("  xyz-hyper pack-private <in.xyz> <out.xyze> [--key-dir <dir>]  Seal a capsule with the existing healing.key (never creates a key)")
	fmt.Println("  xyz-hyper verify-private <file.xyze> [--key-dir <dir>]  Open a sealed capsule; wrong key is refused")
	fmt.Println("  xyz-hyper help        Show this menu")
	fmt.Println("  (run from inside the repo folder; first `cd` to it. Build once with: make build -> bin/xyz-hyper)")
}

func cmdPack(args []string) {
	if len(args) < 4 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper pack <src-dir> <out.xyz>\n")
		os.Exit(2)
	}
	capObj, skipped, err := core.PackDirectoryToCapsuleReport(args[2], args[3], "main", "xyz-host")
	if err != nil {
		fmt.Fprintf(os.Stderr, "pack failed: %v\n", err)
		os.Exit(1)
	}
	sz := int64(0)
	if st, _ := os.Stat(args[3]); st != nil {
		sz = st.Size()
	}
	fmt.Printf("PACKED UNIVERSAL .XYZ: %s | size=%dB | blobs=%d | root=%s\n", args[3], sz, capObj.BlobCount, capObj.RootMerkleHex[:16])
	fmt.Printf("SKIPPED %d (symlinks/submodules are never packed)\n", len(skipped))
	for _, s := range skipped {
		fmt.Printf("  skipped: %s\n", s)
	}
}

func cmdVerify(args []string) {
	if len(args) < 3 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper verify <file.xyz>\n")
		os.Exit(2)
	}
	capObj, _, _, err := core.ImportAndVerifyCapsule(args[2])
	if err != nil {
		fmt.Fprintf(os.Stderr, "VERIFY FAILED: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("VERIFIED UNIVERSAL .XYZ: %s | branches=%d | blobs=%d | root=%s (OK)\n",
		args[2], capObj.BranchCount, capObj.BlobCount, capObj.RootMerkleHex[:16])
}

func cmdUnpack(args []string) {
	overwrite := false
	rest := args[:0:0]
	for _, a := range args {
		if a == "--overwrite" {
			overwrite = true
			continue
		}
		rest = append(rest, a)
	}
	args = rest
	if len(args) < 5 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper unpack <file.xyz> <branch> <dest-dir> [--overwrite]\n")
		os.Exit(2)
	}
	var n int
	var err error
	if overwrite {
		n, err = core.UnpackCapsuleBranchOpts(args[2], args[3], args[4], true)
	} else {
		n, err = core.UnpackCapsuleBranch(args[2], args[3], args[4])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "UNPACK FAILED: %v\n", err)
		os.Exit(1)
	}
	// Printed only after every path level was Lstat-checked and every file written with O_EXCL (0600).
	fmt.Printf("UNPACKED .XYZ BRANCH %q -> %s (%d files, zip-slip verified)\n", args[3], args[4], n)
}

func cmdBranch(args []string) {
	var forget []string
	rest := args[:0:0]
	for i := 0; i < len(args); i++ {
		if args[i] == "--forget" && i+1 < len(args) {
			forget = append(forget, args[i+1])
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	args = rest
	if len(args) < 6 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper branch <file.xyz> <parent> <new-branch> <author> [--forget <path>]...\n")
		os.Exit(2)
	}
	capObj, err := core.BranchCapsuleFile(args[2], args[3], args[4], args[5], forget...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "BRANCH FAILED: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("BRANCHED .XYZ: %s -> %s (by %s) | branches=%d | root=%s\n",
		args[3], args[4], args[5], capObj.BranchCount, capObj.RootMerkleHex[:16])
}

func cmdMerge(args []string) {
	if len(args) < 7 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper merge <file.xyz> <base> <branchA> <branchB> <non-author-verifier>\n")
		os.Exit(2)
	}
	res, capObj, err := core.MergeCapsuleFile(args[2], args[3], args[4], args[5], args[6])
	if err != nil {
		fmt.Fprintf(os.Stderr, "MERGE BLOCKED: %v (conflicts=%v)\n", err, res.ConflictPaths)
		os.Exit(1)
	}
	fmt.Printf("MERGED .XYZ: %s + %s -> %s (verified by %s) | paths=%d | root=%s\n",
		args[4], args[5], args[3], args[6], len(res.MergedPaths), capObj.RootMerkleHex[:16])
}

func cmdNetServe(args []string) {
	if len(args) < 5 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper net-serve <listen-udp-addr> <secret> <out-file>\n")
		os.Exit(2)
	}
	runUDPServer(args[2], args[3], args[4])
}

func cmdNetSend(args []string) {
	if len(args) < 5 {
		fmt.Fprintf(os.Stderr, "usage: xyz-hyper net-send <vps-udp-addr> <secret> <in-file>\n")
		os.Exit(2)
	}
	runUDPClient(args[2], args[3], args[4])
}

func cmdMap(args []string) {
	outHTML := argOr(args, 2, "xyz-architecture-live.html")
	extraDirs := []string{"./kernel"}
	if len(args) >= 4 {
		extraDirs = args[3:]
	}
	generateLiveArchitectureMap(extraDirs, outHTML)
}

func cmdHolo(args []string) {
	dir, sym, outMD := "./kernel", "", "HOLO-CAUSAL-GRAPH.md"
	if len(args) >= 4 && args[2] == "--dir" {
		dir = args[3]
		outMD = filepath.Base(filepath.Clean(dir)) + "-HOLO-GRAPH.md"
		sym = argOr(args, 4, "")
	} else {
		sym = argOr(args, 2, "")
	}
	runHoloCausalGraph(dir, sym, outMD)
}

func cmdApp(args []string) {
	args, lan := takeLanFlag(args)
	listen := argOr(args, 2, "127.0.0.1:8788")
	dataDir := argOr(args, 3, os.Getenv("XYZ_CARE_DATA_DIR"))
	runWarmHumanApp(listen, dataDir, lan)
}

func runWarmHumanApp(listenAddr, dataDir string, lan bool) {
	if _, err := resolveBindAuth(listenAddr, lan, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "warm app: %v\n", err)
		os.Exit(2)
	}
	dataDir, err := warmDataDir(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "app 启动失败：%v\n", err)
		os.Exit(1)
	}
	h, err := newWarmHumanAppHandler(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "app 启动失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Printf("XYZ WARM MUTUAL-AID PWA listening on http://%s (data=%s)\n", listenAddr, dataDir)
	serveGuarded("warm app", listenAddr, lan, dataDir, h)
}

func cmdDoctor(args []string) {
	findings := runCodeSelfDoctor("./kernel")
	if len(args) >= 3 && args[2] == "--all" {
		findings = append(findings, runCodeSelfDoctor("./cmd/xyz-hyper")...)
	}
	fmt.Printf("XYZ SELF-DOCTOR: %d finding(s)\n", len(findings))
	for _, f := range findings {
		fmt.Printf("  [%s] %s (%s) -> %s\n", f.Severity, f.File, f.Metric, f.Advice)
	}
	if len(findings) > 0 {
		os.Exit(1)
	}
}

func cmdWorkspace(args []string) {
	root := argOr(args, 2, os.Getenv("XYZ_WORKSPACE_ROOT"))
	bridge, err := core.NewLocalFSWorkspaceBridge(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workspace error: %v (set XYZ_WORKSPACE_ROOT or pass path)\n", err)
		os.Exit(2)
	}
	snap, err := bridge.InspectLiveWorkspace()
	if err != nil {
		fmt.Fprintf(os.Stderr, "inspect failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("UNIVERSAL WORKSPACE BRIDGE: acks=%d | sparks=%d | actors=%v | states=%v | root=%s\n",
		snap.AckCount, snap.SparkCount, snap.ActorCounts, snap.StateCounts, snap.LedgerRootHex[:16])
	if len(args) >= 4 {
		capObj, err := bridge.ExportPortableTruthCapsule(args[3])
		if err != nil {
			fmt.Fprintf(os.Stderr, "export failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("EXPORTED SANITIZED PORTABLE TRUTH .XYZ: %s (root=%s, 0 host paths leaked)\n", args[3], capObj.RootMerkleHex[:16])
	}
}

func cmdHostPulse(args []string) {
	truthRoot := argOr(args, 2, os.Getenv("XYZ_WORKSPACE_ROOT"))
	receiptsRoot := argOr(args, 3, os.Getenv("XYZ_RECEIPTS_ROOT"))
	fmt.Printf("========================================================================\n")
	fmt.Printf("  XYZ UNIVERSAL HOST-PULSE (CODE <-> LOCAL DATA STRICTLY SEPARATED)\n")
	fmt.Printf("========================================================================\n")
	if truthRoot != "" {
		if br, err := core.NewLocalFSWorkspaceBridge(truthRoot); err == nil {
			if snap, err := br.InspectLiveWorkspace(); err == nil {
				fmt.Printf("[Truth Mount  ] acks=%d | sparks=%d | actors=%v | root=%s\n",
					snap.AckCount, snap.SparkCount, snap.ActorCounts, snap.LedgerRootHex[:16])
			}
		}
	}
	for _, m := range core.InspectExternalMounts(map[string]string{
		"truth_dir":    filepath.Join(truthRoot, "truth"),
		"receipts_dir": receiptsRoot,
	}) {
		fmt.Printf("[Host Mount   ] %-14s exists=%v | entries=%d | key_files=%d\n", m.Label, m.Exists, m.EntryCount, m.KeyFiles)
	}
	if tmpD, err := os.MkdirTemp("", "xyz-hp-*"); err == nil {
		if cal, err := core.ProbeHostHardwareLive(tmpD); err == nil {
			fmt.Printf("[Host Silicon ] %s/%s (%d CPUs) | CAS=%.1fns | mmap=%.1fns | fsync=%.0fus\n",
				runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), cal.ProbedCASNS, cal.ProbedMmapNS, cal.ProbedFsyncUS)
		}
		_ = os.RemoveAll(tmpD)
	}
	fmt.Printf("========================================================================\n")
}

func runHyperScorecard() {
	fmt.Printf("====================================================================\n")
	fmt.Printf("  XYZ HYPER-KERNEL LIVE SCORECARD (%s/%s, %d CPUs)\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
	fmt.Printf("====================================================================\n")
	tmp, err := os.MkdirTemp("", "xyz-hyper-bench-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "tempdir error: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmp)

	cal, err := core.ProbeHostHardwareLive(filepath.Join(tmp, "probe"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "probe error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[1/7] LIVE HARDWARE PROBE   | Counter=%.1fns | CAS=%.1fns | Mmap=%.1fns | SSD_fsync=%.1fus\n",
		cal.ProbedCounterNS, cal.ProbedCASNS, cal.ProbedMmapNS, cal.ProbedFsyncUS)
	scoreMmapAndNSGA2(tmp, cal)
	scoreMerkleAndCoW(tmp)
	fmt.Printf("====================================================================\n")
}

func scoreMmapAndNSGA2(tmp string, cal core.OnlineCalibration) {
	idxPath := filepath.Join(tmp, "100k.midx")
	tokens := make([]string, 100000)
	for i := range tokens {
		tokens[i] = fmt.Sprintf("wish_%06d", i)
	}
	_ = core.BuildMmapIndexFile(idxPath, tokens)
	tOpen := time.Now()
	if idx, err := core.OpenMmapIndex(idxPath, false); err == nil {
		openDur := time.Since(tOpen)
		tHit := time.Now()
		for i := 0; i < 50000; i++ {
			_, _, _ = idx.LookupZeroCopy("wish_099999")
		}
		hitNS := float64(time.Since(tHit).Nanoseconds()) / 50000.0
		_ = idx.Close()
		fmt.Printf("[2/7] MMAP ZERO-COPY (100K) | ColdStart=%v | O(1)_Hit=%.1fns\n", openDur, hitNS)
	}
	tEvo := time.Now()
	evo := core.RunNSGA2Evolution(cal, 100000, 40, 25, 42)
	fmt.Printf("[3/7] NSGA-II 12D PARETO    | 25_Gens=%v | Lat=%.2fus->%.2fus | Knee=%s\n",
		time.Since(tEvo), evo.Gen0BestLatencyUS, evo.FinalBestLatUS, evo.EvolvedKnee.Knob.Name)
}

func scoreMerkleAndCoW(tmp string) {
	a, b := core.NewFastMerkleTrie(), core.NewFastMerkleTrie()
	payload := []byte("verified-memory-payload-64-bytes-long-for-realistic-wire-sizing!")
	for i := 0; i < 100000; i++ {
		k := fmt.Sprintf("mem_%06d", i)
		a.Put(k, payload)
		b.Put(k, payload)
	}
	a.Put("earth_delta_1", payload)
	b.Put("mars_delta_1", payload)
	a.Commit()
	b.Commit()
	tSync := time.Now()
	st := core.ReconcileBidirectional(a, b)
	fmt.Printf("[4/7] MERKLE DELTA (100K)   | Sync=%v | Deltas=%d | Wire=%dB vs %dB (%.1fx saving)\n",
		time.Since(tSync), st.DeltaKeysSent, st.DeltaWireBytes, st.NaiveFullBytes, st.BandwidthSavingX)

	bs := core.NewContentBlobStore()
	base := core.NewBaseCoWLayer("main", bs)
	base.Write("kernel.go", []byte("package kernel"))
	tFork := time.Now()
	for i := 0; i < 1000; i++ {
		_ = base.ForkZeroCopy(fmt.Sprintf("w-%d", i), fmt.Sprintf("a-%d", i))
	}
	fmt.Printf("[5/7] COW LAYERFS+ (1K AGT) | 1000_Forks=%v (%.1fns/agent) | 0_bytes_copied\n",
		time.Since(tFork), float64(time.Since(tFork).Nanoseconds())/1000.0)

	shDir := filepath.Join(tmp, "sh16")
	if sh, err := core.OpenShardedMmapWAL(shDir, 16); err == nil {
		for i := 0; i < 1000; i++ {
			_ = sh.PutDurable(fmt.Sprintf("k_%04d", i), false)
		}
		_ = sh.CompactAllShards()
		_ = sh.Close()
		tRec := time.Now()
		if sh2, _ := core.OpenShardedMmapWAL(shDir, 16); sh2 != nil {
			_ = sh2.Close()
		}
		fmt.Printf("[6/7] 16-SHARD CHECKPOINT   | ParallelMmapColdRecovery(1K)=%v\n", time.Since(tRec))
	}

	cConn, sConn := net.Pipe()
	sa, sb := core.NewFastMerkleTrie(), core.NewFastMerkleTrie()
	sa.Put("hello_world", payload)
	go func() { defer sConn.Close(); _ = core.WireMerkleSyncServer(sConn, sa) }()
	tWire := time.Now()
	nD, wB, _ := core.WireMerkleSyncClient(cConn, sb)
	_ = cConn.Close()
	xyzFile := filepath.Join(tmp, "self.xyz")
	_, _ = core.ExportCoWToCapsule(xyzFile, []*core.CoWLayer{base}, bs)
	imp, _, _, vErr := core.ImportAndVerifyCapsule(xyzFile)
	fmt.Printf("[7/7] WIRE SYNC + .XYZ FILE | WireSync=%v (%d key, %dB) | .xyzVerify=%v (root=%s)\n",
		time.Since(tWire), nD, wB, vErr == nil, imp.RootMerkleHex[:12])
}
