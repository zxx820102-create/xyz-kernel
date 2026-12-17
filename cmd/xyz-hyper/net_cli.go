package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// runUDPServer listens on a real UDP port, performs a 2-step X25519 Ephemeral Perfect Forward
// Secrecy handshake (RFC 7748 + HKDF-SHA256) with anti-replay protection, and receives multi-block
// GF(256) Cauchy Reed-Solomon MDS + AES-256-GCM datagrams without retransmission.
func runUDPServer(listenAddr, secret, outFile string) {
	addr, err := net.ResolveUDPAddr("udp", listenAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve %s: %v\n", listenAddr, err)
		os.Exit(1)
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen udp %s: %v\n", listenAddr, err)
		os.Exit(1)
	}
	defer conn.Close()
	_ = conn.SetReadBuffer(4 << 20)
	fmt.Printf("XYZ-NET PFS+RS(GF256) UDP SERVER listening on %s -> %s\n", listenAddr, outFile)

	var sessionKey [32]byte
	handshakeDone := false
	var replayWin core.AntiReplayWindow
	var recv []core.XYZPacket
	expectedGroups := 0
	buf := make([]byte, 65535)
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))

	for {
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		if n < 2 {
			continue
		}
		if buf[0] == 0x01 && n == 33 {
			if k, ok := handleUDPHandshake(conn, remoteAddr, buf[1:33], secret); ok {
				sessionKey = k
				handshakeDone = true
			}
			continue
		}
		if buf[0] != 0x03 || !handshakeDone || n < 28 {
			continue
		}
		seq := binary.LittleEndian.Uint64(buf[1:9])
		if !replayWin.CheckAndAccept(seq) {
			continue
		}
		expectedGroups = int(binary.LittleEndian.Uint32(buf[9:13]))
		recv = append(recv, parseUDPDataFrame(buf[:n]))
		if expectedGroups > 0 && tryFinalizeUDPStream(sessionKey, recv, expectedGroups, outFile) {
			return
		}
	}
	fmt.Fprintf(os.Stderr, "timeout before sufficient shards arrived (got %d packets)\n", len(recv))
	os.Exit(1)
}

func handleUDPHandshake(conn *net.UDPConn, remote *net.UDPAddr, peerPub []byte, secret string) ([32]byte, bool) {
	srvHS, hErr := core.NewEphemeralHandshake()
	if hErr != nil {
		return [32]byte{}, false
	}
	k, dErr := srvHS.DeriveForwardSecretKey(peerPub, []byte(secret))
	if dErr != nil {
		return [32]byte{}, false
	}
	reply := append([]byte{0x02}, srvHS.Pub...)
	_, _ = conn.WriteToUDP(reply, remote)
	return k, true
}

func parseUDPDataFrame(frame []byte) core.XYZPacket {
	ct := make([]byte, len(frame)-27)
	copy(ct, frame[27:])
	return core.XYZPacket{
		GroupID:    binary.LittleEndian.Uint32(frame[13:17]),
		ShardIdx:   binary.LittleEndian.Uint16(frame[17:19]),
		DataCount:  binary.LittleEndian.Uint16(frame[19:21]),
		ParityCnt:  binary.LittleEndian.Uint16(frame[21:23]),
		OrigLen:    binary.LittleEndian.Uint32(frame[23:27]),
		Ciphertext: ct,
	}
}

func tryFinalizeUDPStream(sessionKey [32]byte, recv []core.XYZPacket, expectedGroups int, outFile string) bool {
	data, recCnt, dErr := core.DecodeFECStream(sessionKey, recv, expectedGroups)
	if dErr != nil {
		return false
	}
	if wErr := os.WriteFile(outFile, data, 0o644); wErr != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", outFile, wErr)
		os.Exit(1)
	}
	fmt.Printf("RECEIVED 100%% PFS+RS VERIFIED STREAM: %dB (%d groups) -> %s (0-RTT recovered=%d shards)\n",
		len(data), expectedGroups, outFile, recCnt)
	return true
}

// runUDPClient negotiates an ephemeral X25519 PFS session key over UDP and streams any file
// using GF(256) Cauchy Reed-Solomon MDS + AES-256-GCM with monotonic anti-replay sequence numbers.
func runUDPClient(targetAddr, secret, inFile string) {
	data, err := os.ReadFile(inFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", inFile, err)
		os.Exit(1)
	}
	addr, err := net.ResolveUDPAddr("udp", targetAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve %s: %v\n", targetAddr, err)
		os.Exit(1)
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "dial udp %s: %v\n", targetAddr, err)
		os.Exit(1)
	}
	defer conn.Close()

	sessionKey := performUDPClientHandshake(conn, secret)
	pkts, nGroups, err := core.EncodeFECStream(sessionKey, data, core.StreamFECChunkSize, 8, 0.20)
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode fec stream: %v\n", err)
		os.Exit(1)
	}
	for i, pkt := range pkts {
		hdr := make([]byte, 27)
		hdr[0] = 0x03
		binary.LittleEndian.PutUint64(hdr[1:9], uint64(i+1))
		binary.LittleEndian.PutUint32(hdr[9:13], uint32(nGroups))
		binary.LittleEndian.PutUint32(hdr[13:17], pkt.GroupID)
		binary.LittleEndian.PutUint16(hdr[17:19], pkt.ShardIdx)
		binary.LittleEndian.PutUint16(hdr[19:21], pkt.DataCount)
		binary.LittleEndian.PutUint16(hdr[21:23], pkt.ParityCnt)
		binary.LittleEndian.PutUint32(hdr[23:27], pkt.OrigLen)
		if _, err := conn.Write(append(hdr, pkt.Ciphertext...)); err != nil {
			fmt.Fprintf(os.Stderr, "udp write: %v\n", err)
			os.Exit(1)
		}
		time.Sleep(150 * time.Microsecond)
	}
	fmt.Printf("STREAMED WITH X25519 PFS + GF(256) RS: %dB (%d groups, %d packets) -> %s\n", len(data), nGroups, len(pkts), targetAddr)
}

func performUDPClientHandshake(conn *net.UDPConn, secret string) [32]byte {
	cliHS, err := core.NewEphemeralHandshake()
	if err != nil {
		fmt.Fprintf(os.Stderr, "x25519 init: %v\n", err)
		os.Exit(1)
	}
	if _, err := conn.Write(append([]byte{0x01}, cliHS.Pub...)); err != nil {
		fmt.Fprintf(os.Stderr, "send hello: %v\n", err)
		os.Exit(1)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	rep := make([]byte, 64)
	n, err := conn.Read(rep)
	if err != nil || n != 33 || rep[0] != 0x02 {
		fmt.Fprintf(os.Stderr, "handshake failed: n=%d err=%v\n", n, err)
		os.Exit(1)
	}
	sessionKey, err := cliHS.DeriveForwardSecretKey(rep[1:33], []byte(secret))
	if err != nil {
		fmt.Fprintf(os.Stderr, "pfs derive: %v\n", err)
		os.Exit(1)
	}
	return sessionKey
}

// runEvolutionCompass verifies all 5 living-kernel fitness gates and ranks top physical gaps.
func runEvolutionCompass() {
	fmt.Printf("====================================================================\n")
	fmt.Printf("  XYZ SOVEREIGN LIVING KERNEL — SELF-EVOLUTION COMPASS (%s/%s)\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("====================================================================\n")

	tmp, err := os.MkdirTemp("", "xyz-evolve-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "tempdir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmp)

	rA := core.ComputeCapsuleRootV2([]core.CapsuleBranchMeta{{Name: "m", Author: "a", Overlay: map[string]string{"a": "H1", "b": "H2"}}})
	rB := core.ComputeCapsuleRootV2([]core.CapsuleBranchMeta{{Name: "m", Author: "a", Overlay: map[string]string{"a=H1;b": "H2"}}})
	g1 := rA != rB

	mesh := core.NewCompressedDAGMesh()
	_, _ = mesh.AddMeshNode("memory", "compass", nil, bytes.Repeat([]byte("XYZ Living Civilization Memory — Sovereign Kernel\n"), 40), nil)
	g2 := mesh.Stats().CompressionRatio > 5.0

	cal, err := core.ProbeHostHardwareLive(filepath.Join(tmp, "probe"))
	evo := core.RunNSGA2Evolution(cal, 100000, 30, 15, 42)
	g3 := err == nil && evo.EvolvedKnee.SafetyPass && evo.FinalBestLatUS <= evo.Gen0BestLatencyUS

	prog := core.CompileXYZLang("PUSH 6\nPUSH 7\nMUL\nHALT")
	vmRes, vmErr := core.ExecuteXYZLang(prog, 50, nil)
	g4 := vmErr == nil && vmRes.TopValue == "42"

	key := sha256.Sum256([]byte("compass-key"))
	pkts, _ := core.EncodeFECBlock(key, 1, []byte("Sovereign Living Kernel Payload!"), 4, 2)
	rec, recCnt, fErr := core.DecodeFECBlock(key, pkts[1:])
	g5 := fErr == nil && recCnt == 1 && string(rec) == "Sovereign Living Kernel Payload!"

	fmt.Printf("FITNESS GATES | .xyz-v2=%v | CompDAG=%.1fx(%v) | NSGA2-12D=%.1fus(%v) | XYZ-Lang=%v | 0RTT-FEC=%v\n",
		g1, mesh.Stats().CompressionRatio, g2, evo.FinalBestLatUS, g3, g4, g5)

	tensor := core.LiveNestedLimitConeTensor()
	walls := tensor.AuditImpossibilityWalls()
	ranked := tensor.RankByLargestGap()
	fmt.Printf("IMPOSSIBILITY WALLS (CAP/FLP/Godel/NoCloning) | violated=%d (FAIL-CLOSED OK)\n", len(walls))
	fmt.Printf("TOP EVOLUTION TARGETS (ranked by Log10 distance from physical floor):\n")
	limit := 4
	if len(ranked) < limit {
		limit = len(ranked)
	}
	for i := 0; i < limit; i++ {
		ax := ranked[i]
		fmt.Printf("  -> [%s] %s: current=%.3g %s | floor=%.3g %s | log10_gap=%.2f\n",
			ax.Level, ax.Name, ax.Current, ax.Unit, ax.PhysicalFloor, ax.Unit, ax.Log10Gap)
	}
	fmt.Printf("====================================================================\n")
}

// runLocalSOCKS5 opens a passive user-space RFC 1928 SOCKS5 listener on localhost (0 OS proxy mutations).
func runLocalSOCKS5(listenAddr string) {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "socks5 listen %s: %v\n", listenAddr, err)
		os.Exit(1)
	}
	defer ln.Close()
	fmt.Printf("XYZ-HYPER ZERO-SIDE-EFFECT SOCKS5 LISTENER on %s (Ctrl+C for instant 0-residue stop)\n", listenAddr)
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go func(conn net.Conn) {
			defer conn.Close()
			_ = core.RelaySOCKS5WithDialer(conn, func(target string) (net.Conn, error) {
				return net.DialTimeout("tcp", target, 10*time.Second)
			})
		}(c)
	}
}

func runLiveNervousOrganism() {
	tmpDir, err := os.MkdirTemp("", "xyz-nervous-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "nervous tmpdir failed: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	var masterKey [32]byte
	_, _ = rand.Read(masterKey[:])
	ns, err := core.BootCivilizationNervousSystem(tmpDir, core.EnvBalancedMac, &masterKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nervous boot failed: %v\n", err)
		os.Exit(1)
	}
	defer ns.Close()

	// Demo only: a locally generated root key. The trusted root is passed in by the caller;
	// choosing the real one is the owner's decision, not made here.
	rootPub, rootPriv, _ := ed25519.GenerateKey(rand.Reader)
	workerPub, _, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	rootCap, _ := core.IssueRootConsent(rootPriv, hex.EncodeToString(rootPub), "wish", now.Add(-time.Minute), now.Add(time.Hour))
	childCap, _ := core.DelegateConsent(rootCap, rootPriv, hex.EncodeToString(workerPub), "wish/heal", now.Add(30*time.Minute))
	peerHS, _ := core.NewEphemeralHandshake()

	rcpt, err := ns.ProcessLiveRequest([]core.ConsentCapability{rootCap, childCap}, rootPub, "wish/heal", peerHS.Pub, "live-wish-1", []byte("interstellar-healing"), now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nervous request failed: %v\n", err)
		os.Exit(1)
	}
	gen0, gen5, err := ns.EvolveElitistSpiral(5, 8, 20261215)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nervous evolution failed: %v\n", err)
		os.Exit(1)
	}
	audit, err := ns.SelfAuditOrganism(now)
	if err != nil || !audit.Healthy {
		fmt.Fprintf(os.Stderr, "nervous self-audit failed: err=%v audit=%+v\n", err, audit)
		os.Exit(1)
	}
	ab, err := core.RunControlledABEvolution(tmpDir, 4, 16)
	if err != nil {
		fmt.Fprintf(os.Stderr, "nervous A/B failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("========================================================================\n")
	fmt.Printf("  XYZ CIVILIZATION NERVOUS SYSTEM LIVE PULSE (%s/%s)\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("========================================================================\n")
	fmt.Printf("[13-Organ E2E] latency=%.0fus | node=%d | pfs=%s | sha=%s\n", rcpt.ElapsedUS, rcpt.RoutedNodeID, rcpt.SessionKeyFP, rcpt.StoredSHA256)
	fmt.Printf("[DNA Spiral  ] Gen0->Gen5 modeled fitness=%.2f -> %.2f (+%.2f) | Lineage=%d verified genomes\n", gen0, gen5, gen5-gen0, len(ns.Lineage))
	fmt.Printf("[ControlledAB] synthetic serial 16 writes + 64 checked reads/round | median %d vs %dns/round | shards=%d vs %d | pairs=%d wins>=5%%=%d match=%v screening_pass=%v reason=%q (not deployed)\n",
		ab.BaselineNs, ab.CandidateNs, ab.BaselineShards, ab.CandidateShards, len(ab.Pairs), ab.Wins, ab.OutputsMatch, ab.Promoted, ab.RejectReason)
	fmt.Printf("[JEPA] request_action=%d trained=%v (sample coverage only, no action applied)\n", rcpt.JEPAAction, ns.JEPA.IsTrained())
	fmt.Printf("[Self-Audit  ] EncBoundary=%v | MutantKill=%.0f%% | RealityObs=%s | TopGap=%s (%.2f)\n",
		audit.EncryptionBoundary, audit.MutantKillRate*100, audit.RealityObsID, audit.TopPhysicalGapName, audit.TopPhysicalGapLog)
	ts := core.NewTriSpiralRouter()
	if wc, wErr := ts.PublishSmall(core.WisdomCapsule{
		Domain: "memory", AuthorID: "node-a", Problem: "single vault cap", Method: "multi-vol shard", Counterexample: "20k cap test",
	}); wErr == nil {
		_, _ = ts.PromoteToMedium(wc.ID, "node-b", true)
		_, _ = ts.PromoteToLarge(wc.ID, "node-c", 5.0, true)
		_, _ = ts.AbsorbIntoSmall(wc.ID)
	}
	sCnt, mCnt, lCnt, fCnt := ts.Counts()
	fmt.Printf("[Tri-Spiral  ] small=%d medium=%d large=%d failed_lessons=%d\n", sCnt, mCnt, lCnt, fCnt)
	fmt.Printf("========================================================================\n")
}
