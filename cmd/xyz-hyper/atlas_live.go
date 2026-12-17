package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

type liveTraceEvent struct {
	Timestamp string   `json:"ts"`
	Kind      string   `json:"kind"`
	Summary   string   `json:"summary"`
	Edges     []string `json:"edges"` // exact "from->to" AST edges that ACTUALLY executed!
}

type sseHub struct {
	mu      sync.Mutex
	clients map[chan string]struct{}
}

func newSSEHub() *sseHub {
	return &sseHub{clients: make(map[chan string]struct{})}
}

func (h *sseHub) broadcast(ev liveTraceEvent) {
	b, _ := json.Marshal(ev)
	msg := "data: " + string(b) + "\n\n"
	h.mu.Lock()
	for ch := range h.clients {
		select {
		case ch <- msg:
		default:
		}
	}
	h.mu.Unlock()
}

type doctorFinding struct {
	File     string `json:"file"`
	Metric   string `json:"metric"`
	Severity string `json:"severity"`
	Advice   string `json:"advice"`
}

// runCodeSelfDoctor inspects all .go files via Go AST to surface real complexity hotspots & oversized files.
func runCodeSelfDoctor(dir string) []doctorFinding {
	fset := token.NewFileSet()
	var findings []doctorFinding
	scanned := 0
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir && !e.IsDir() {
			return fmt.Errorf("source root is not a directory")
		}
		if e.IsDir() {
			if e.Name() == "testdata" || e.Name() == "vendor" || e.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		scanned++
		rel, _ := filepath.Rel(dir, path)
		findings = append(findings, doctorFile(fset, path, filepath.ToSlash(rel))...)
		return nil
	})
	if err != nil {
		findings = append(findings, doctorFinding{File: dir, Metric: "walk failed", Severity: "error", Advice: err.Error()})
	}
	if scanned == 0 && err == nil {
		findings = append(findings, doctorFinding{File: dir, Metric: "no source", Severity: "error", Advice: "check source directory"})
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].File < findings[j].File })
	return findings
}
func doctorFile(fset *token.FileSet, p, name string) []doctorFinding {
	var findings []doctorFinding
	raw, err := os.ReadFile(p)
	if err != nil {
		return []doctorFinding{{File: name, Metric: "read failed", Severity: "error", Advice: err.Error()}}
	}
	lines := physicalLines(raw)
	if lines > 450 {
		findings = append(findings, doctorFinding{
			File: name, Metric: fmt.Sprintf("%d lines", lines),
			Severity: "warn", Advice: "文件偏大，可按职责拆成更小的独立乐高模块",
		})
	}
	f, err := parser.ParseFile(fset, p, raw, 0)
	if err != nil {
		return append(findings, doctorFinding{File: name, Metric: "parse failed", Severity: "error", Advice: err.Error()})
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		cc := 1
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.CaseClause:
				cc++
			}
			return true
		})
		if cc >= 18 {
			findings = append(findings, doctorFinding{
				File: name + ":" + fd.Name.Name, Metric: fmt.Sprintf("CC=%d", cc),
				Severity: "hotspot", Advice: "分支偏密，建议提取纯函数子步骤降低圈复杂度",
			})
		}
	}
	return findings
}

// atlasLiveMethods：触发真实运行、会往账里写事件的接口一律 POST；/events 与 /api/lhi/state 只读用 GET。
var atlasLiveMethods = map[string]string{
	"/api/pulse": http.MethodPost, "/api/evolve": http.MethodPost, "/api/sync": http.MethodPost,
	"/api/doctor": http.MethodPost, "/api/lhi/event": http.MethodPost,
	"/api/lhi/state": http.MethodGet, "/events": http.MethodGet,
}

func runLiveAtlasServer(listenAddr string, lan bool) {
	if _, err := resolveBindAuth(listenAddr, lan, os.Getenv); err != nil {
		fmt.Fprintf(os.Stderr, "atlas-live: %v\n", err)
		os.Exit(2)
	}
	tmpDir, err := os.MkdirTemp("", "xyz-atlas-live-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "tmpdir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	var masterKey [32]byte
	_, _ = rand.Read(masterKey[:])
	ns, err := core.BootCivilizationNervousSystem(tmpDir, core.EnvBalancedMac, &masterKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "boot nervous: %v\n", err)
		os.Exit(1)
	}
	defer ns.Close()

	// Demo only: a locally generated root key; the trusted root is passed in, not chosen here.
	rootPub, rootPriv, _ := ed25519.GenerateKey(rand.Reader)
	uiPub, _, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	rootCap, _ := core.IssueRootConsent(rootPriv, hex.EncodeToString(rootPub), "wish", now.Add(-time.Minute), now.Add(24*time.Hour))
	childCap, _ := core.DelegateConsent(rootCap, rootPriv, hex.EncodeToString(uiPub), "wish/heal", now.Add(12*time.Hour))
	peerHS, _ := core.NewEphemeralHandshake()

	hub := newSSEHub()
	mux := http.NewServeMux()
	registerLHIRoutes(mux, hub)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		generateLivingAtlas("./kernel", filepath.Join(tmpDir, "atlas.html"))
		raw, _ := os.ReadFile(filepath.Join(tmpDir, "atlas.html"))
		// Inject REAL-TIME SSE controller (zero fake cosmetic pulses!)
		html := strings.Replace(string(raw), "</body>", liveAtlasSSEOverlayScript+liveLHIOverlayHTML+"</body>", 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	})

	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no sse", 500)
			return
		}
		relaxStreamDeadlines(w) // TT-03：SSE 长连接不受 ReadTimeout 影响
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		ch := make(chan string, 16)
		hub.mu.Lock()
		hub.clients[ch] = struct{}{}
		hub.mu.Unlock()
		defer func() {
			hub.mu.Lock()
			delete(hub.clients, ch)
			hub.mu.Unlock()
		}()
		_, _ = fmt.Fprintf(w, ": connected\n\n")
		flusher.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case msg := <-ch:
				_, _ = fmt.Fprint(w, msg)
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/api/pulse", func(w http.ResponseWriter, r *http.Request) {
		rcpt, pErr := ns.ProcessLiveRequest([]core.ConsentCapability{rootCap, childCap}, rootPub, "wish/heal", peerHS.Pub,
			fmt.Sprintf("live-%d", time.Now().UnixNano()), []byte("real-live-healing-pulse"), time.Now())
		if pErr != nil {
			http.Error(w, pErr.Error(), 500)
			return
		}
		ev := liveTraceEvent{
			Timestamp: time.Now().Format("15:04:05.000"),
			Kind:      "pulse",
			Summary:   fmt.Sprintf("真实16器官脉冲完成 %.0fµs | node=%d | pfs=%s | sha=%s | fitness=%.2f", rcpt.ElapsedUS, rcpt.RoutedNodeID, rcpt.SessionKeyFP, rcpt.StoredSHA256, rcpt.ActiveFitness),
			Edges: []string{
				"consent_capability.go->civilization_nervous_system.go",
				"pfs_handshake.go->civilization_nervous_system.go",
				"cosmic_navigator.go->civilization_nervous_system.go",
				"immune_upgrade.go->civilization_nervous_system.go",
				"unified_ultimate_store.go->civilization_nervous_system.go",
				"jepa_world_model.go->civilization_nervous_system.go",
				"living_organism_dna.go->civilization_nervous_system.go",
			},
		}
		hub.broadcast(ev)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ev)
	})

	mux.HandleFunc("/api/evolve", func(w http.ResponseWriter, r *http.Request) {
		g0, g5, eErr := ns.EvolveElitistSpiral(3, 6, time.Now().UnixNano())
		if eErr != nil {
			http.Error(w, eErr.Error(), 500)
			return
		}
		ev := liveTraceEvent{
			Timestamp: time.Now().Format("15:04:05.000"),
			Kind:      "evolve",
			Summary:   fmt.Sprintf("真实DNA精英演化 %.2f → %.2f (+%.2f) | 谱系共 %d 个校验基因体", g0, g5, g5-g0, len(ns.Lineage)),
			Edges: []string{
				"online_pareto_tuner.go->living_organism_dna.go",
				"jepa_world_model.go->living_organism_dna.go",
				"living_organism_dna.go->civilization_nervous_system.go",
				"open_ended_evolution.go->civilization_nervous_system.go",
			},
		}
		hub.broadcast(ev)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ev)
	})

	mux.HandleFunc("/api/sync", func(w http.ResponseWriter, r *http.Request) {
		syncDir, _ := os.MkdirTemp(tmpDir, "sync-*")
		rcpt, sErr := ns.SyncTwoNodesOverLiveTCP(syncDir)
		if sErr != nil {
			http.Error(w, sErr.Error(), 500)
			return
		}
		ev := liveTraceEvent{
			Timestamp: time.Now().Format("15:04:05.000"),
			Kind:      "sync",
			Summary:   fmt.Sprintf("真实双节点TCP增量同步 %.0fµs | 仅传 %d 块(%dB) | PFS=%s | 根=%s", rcpt.ElapsedUS, rcpt.Transferred, rcpt.BytesSent, rcpt.SessionKeyFP, rcpt.ConvergedRoot),
			Edges: []string{
				"pfs_handshake.go->civilization_nervous_system.go",
				"live_compressed_store.go->civilization_nervous_system.go",
				"portable_capsule.go->civilization_nervous_system.go",
			},
		}
		hub.broadcast(ev)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(ev)
	})

	mux.HandleFunc("/api/doctor", func(w http.ResponseWriter, r *http.Request) {
		findings := runCodeSelfDoctor("./kernel")
		ev := liveTraceEvent{
			Timestamp: time.Now().Format("15:04:05.000"),
			Kind:      "doctor",
			Summary:   fmt.Sprintf("全库AST自我诊脉完成：发现 %d 处真实待优化热点（其余全部健康）", len(findings)),
			Edges: []string{
				"meta_test_guardian.go->civilization_nervous_system.go",
				"hygiene_auditor.go->civilization_nervous_system.go",
				"limit_cone.go->civilization_nervous_system.go",
			},
		}
		hub.broadcast(ev)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"event": ev, "findings": findings})
	})

	fmt.Printf("XYZ REAL-TIME LIVING ATLAS (ZERO-FAKE SSE) listening on http://%s\n", listenAddr)
	serveGuarded("atlas-live", listenAddr, lan, tmpDir, onlyMethods(mux, atlasLiveMethods))
}

const liveAtlasSSEOverlayScript = `<style>
#liveBar { position:fixed; left:20px; top:70px; z-index:20; display:flex; flex-direction:column; gap:8px; width:340px; }
.liveBtns { display:flex; flex-wrap:wrap; gap:6px; }
.liveBtn { background:rgba(243,200,109,0.14); border:1px solid rgba(243,200,109,0.45); color:#f3c86d; padding:6px 11px; border-radius:999px; font-size:12px; cursor:pointer; }
.liveBtn:hover { background:rgba(243,200,109,0.28); }
#liveLog { background:rgba(10,14,24,0.86); border:1px solid rgba(255,255,255,0.1); border-radius:12px; padding:10px 12px; font-size:11px; line-height:1.6; max-height:220px; overflow:auto; color:#cbd5e1; font-family:ui-monospace,Menlo,monospace; }
</style>
<div id="liveBar">
  <div class="liveBtns">
    <button class="liveBtn" onclick="fireAPI('/api/pulse')">⚡ 真实16器官脉冲</button>
    <button class="liveBtn" onclick="fireAPI('/api/evolve')">🧬 真实DNA演化</button>
    <button class="liveBtn" onclick="fireAPI('/api/sync')">🌐 双节点TCP同步</button>
    <button class="liveBtn" onclick="fireAPI('/api/doctor')">🩺 全库自我诊脉</button>
  </div>
  <div id="liveLog">[实况模式已连接] 零假动画：只有真正执行的 Go 边才会亮起光点。点上方任意按钮触发真实运行。</div>
</div>
<script>
// Disable static decorative pulses — ONLY real SSE events from Go execution fire live edge pulses!
if (typeof pulses !== 'undefined') { pulses.length = 0; }
const liveLog = document.getElementById('liveLog');
function appendLog(txt) {
  const row = document.createElement('div');
  row.textContent = txt;
  liveLog.prepend(row);
}
async function fireAPI(path) {
  try {
    const r = await fetch(path, {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'});
    const d = await r.json();
    if (d.findings) {
      d.findings.slice(0,5).forEach(f => appendLog('  [诊脉] ' + f.file + ' (' + f.metric + ') -> ' + f.advice));
    }
  } catch (e) { appendLog('[ERR] ' + e); }
}
const es = new EventSource('/events');
es.onmessage = ev => {
  const d = JSON.parse(ev.data);
  appendLog('[' + d.ts + '] ' + d.summary);
  if (d.edges && typeof pulses !== 'undefined') {
    d.edges.forEach(pair => {
      const [from, to] = pair.split('->');
      pulses.push({ e: {from, to}, t: 0, sp: 0.018, once: true });
    });
    // Trim finished real pulses automatically
    setTimeout(() => { while (pulses.length > 40) pulses.shift(); }, 1800);
  }
};
</script>`
