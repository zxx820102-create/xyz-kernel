package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type atlasNode struct {
	ID      string   `json:"id"`
	Module  string   `json:"module"`
	Lines   int      `json:"lines"`
	Funcs   int      `json:"funcs"`
	Exports []string `json:"exports"`
	UpCount int      `json:"up_count"`
	DownCnt int      `json:"down_count"`
	IsApex  bool     `json:"is_apex"`
}

type atlasEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func classifyAtlasModule(name string) string {
	switch {
	case strings.Contains(name, "nervous"):
		return "中枢 · 总神经"
	case strings.Contains(name, "capsule") || strings.Contains(name, "cow") || strings.Contains(name, "lang") || strings.Contains(name, "durable"):
		return "基因 · .xyz"
	case strings.Contains(name, "mmap") || strings.Contains(name, "wal") || strings.Contains(name, "store") || strings.Contains(name, "index") || strings.Contains(name, "bloom") || strings.Contains(name, "group") || strings.Contains(name, "hebbian") || strings.Contains(name, "mesh") || strings.Contains(name, "entropy"):
		return "记忆 · 纳秒存储"
	case strings.Contains(name, "pfs") || strings.Contains(name, "consent") || strings.Contains(name, "hygiene") || strings.Contains(name, "immune") || strings.Contains(name, "sybil") || strings.Contains(name, "fast_core"):
		return "主权 · 安全免疫"
	case strings.Contains(name, "transport") || strings.Contains(name, "fec") || strings.Contains(name, "reed") || strings.Contains(name, "socks") || strings.Contains(name, "uds") || strings.Contains(name, "merkle") || strings.Contains(name, "navigator"):
		return "连接 · 协议路由"
	case strings.Contains(name, "pareto") || strings.Contains(name, "nsga") || strings.Contains(name, "limit") || strings.Contains(name, "jepa") || strings.Contains(name, "dna") || strings.Contains(name, "evolution") || strings.Contains(name, "guardian") || strings.Contains(name, "tensor") || strings.Contains(name, "pid"):
		return "演化 · 脑与DNA"
	case strings.Contains(name, "wish") || strings.Contains(name, "wisdom"):
		return "星愿 · 共建"
	default:
		return "现实 · 反馈桥"
	}
}

func parseAtlasFiles(dir string) (map[string]string, map[string]*ast.File, map[string]*atlasNode, error) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, nil, err
	}
	symOwner := map[string]string{}
	fileAST := map[string]*ast.File{}
	nodesMap := map[string]*atlasNode{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		raw, rErr := os.ReadFile(p)
		if rErr != nil {
			continue
		}
		f, pErr := parser.ParseFile(fset, p, raw, 0)
		if pErr != nil {
			continue
		}
		fileAST[e.Name()] = f
		nodesMap[e.Name()] = indexAtlasFileDecls(e.Name(), raw, f, symOwner)
	}
	return symOwner, fileAST, nodesMap, nil
}

func indexAtlasFileDecls(name string, raw []byte, f *ast.File, symOwner map[string]string) *atlasNode {
	nd := &atlasNode{
		ID:     name,
		Module: classifyAtlasModule(name),
		Lines:  strings.Count(string(raw), "\n") + 1,
		IsApex: name == "civilization_nervous_system.go",
	}
	for _, d := range f.Decls {
		switch decl := d.(type) {
		case *ast.FuncDecl:
			nd.Funcs++
			if decl.Recv == nil && decl.Name.IsExported() {
				symOwner[decl.Name.Name] = name
				if len(nd.Exports) < 8 {
					nd.Exports = append(nd.Exports, decl.Name.Name)
				}
			}
		case *ast.GenDecl:
			for _, s := range decl.Specs {
				if ts, ok := s.(*ast.TypeSpec); ok && ts.Name.IsExported() {
					symOwner[ts.Name.Name] = name
					if len(nd.Exports) < 8 {
						nd.Exports = append(nd.Exports, ts.Name.Name)
					}
				}
			}
		}
	}
	return nd
}

func buildAtlasEdges(fileAST map[string]*ast.File, symOwner map[string]string, nodesMap map[string]*atlasNode) []atlasEdge {
	edgeSeen := map[string]bool{}
	var edges []atlasEdge
	for fname, f := range fileAST {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			if owner, exists := symOwner[id.Name]; exists && owner != fname {
				k := owner + "->" + fname
				if !edgeSeen[k] {
					edgeSeen[k] = true
					edges = append(edges, atlasEdge{From: owner, To: fname})
					nodesMap[owner].DownCnt++
					nodesMap[fname].UpCount++
				}
			}
			return true
		})
	}
	return edges
}

func generateLivingAtlas(dir, outPath string) {
	symOwner, fileAST, nodesMap, err := parseAtlasFiles(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "atlas readdir failed: %v\n", err)
		return
	}
	edges := buildAtlasEdges(fileAST, symOwner, nodesMap)

	var nodes []atlasNode
	totalLines := 0
	for _, nd := range nodesMap {
		totalLines += nd.Lines
		nodes = append(nodes, *nd)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})

	clusters := computeAtlasClusters(nodes, edges)
	payload, _ := json.Marshal(map[string]any{
		"generated": time.Now().Format("2006-01-02 15:04:05 +08"),
		"files":     len(nodes),
		"edges":     len(edges),
		"lines":     totalLines,
		"nodes":     nodes,
		"links":     edges,
		"clusters":  clusters,
	})

	html := strings.Replace(livingAtlasHTMLTemplate, "__ATLAS_JSON__", string(payload), 1)
	if err := os.WriteFile(outPath, []byte(html), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write atlas failed: %v\n", err)
		return
	}
	fmt.Printf("GENERATED LIVING CODE FLOW ATLAS: %s (%d files, %d live edges, %d lines)\n", outPath, len(nodes), len(edges), totalLines)
}

const livingAtlasHTMLTemplate = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ · 活体代码星图与极简疗愈种子</title>
<style>
  :root { --bg:#07090f; --panel:rgba(16,21,34,0.82); --line:rgba(255,255,255,0.09); --text:#edf2ff; --muted:#95a3bd; --gold:#f3c86d; }
  * { box-sizing:border-box; margin:0; padding:0; }
  body { background:radial-gradient(circle at 50% 42%, #11182b 0%, #07090f 70%); color:var(--text); font-family:-apple-system,BlinkMacSystemFont,"SF Pro Display","PingFang SC",sans-serif; height:100vh; overflow:hidden; display:flex; flex-direction:column; }
  header { height:56px; padding:0 22px; display:flex; align-items:center; justify-content:space-between; border-bottom:1px solid var(--line); backdrop-filter:blur(14px); background:rgba(7,9,15,0.72); z-index:10; }
  .brand { font-size:15px; font-weight:600; letter-spacing:0.06em; color:var(--gold); }
  .tabs { display:flex; gap:8px; }
  .tab { background:transparent; border:1px solid var(--line); color:var(--muted); padding:6px 14px; border-radius:999px; cursor:pointer; font-size:13px; transition:.2s; }
  .tab.active { background:rgba(243,200,109,0.16); border-color:var(--gold); color:var(--gold); }
  .meta { font-size:12px; color:var(--muted); }
  main { flex:1; position:relative; }
  canvas { width:100%; height:100%; display:block; }
  #inspector { position:absolute; right:20px; top:20px; width:300px; background:var(--panel); border:1px solid var(--line); border-radius:16px; padding:16px; backdrop-filter:blur(16px); display:none; }
  #inspector h3 { font-size:15px; color:var(--gold); margin-bottom:6px; word-break:break-all; }
  #inspector .badge { display:inline-block; font-size:11px; padding:2px 8px; border-radius:999px; background:rgba(255,255,255,0.08); margin-bottom:10px; }
  #inspector .kv { font-size:12px; color:var(--muted); line-height:1.7; }
  #inspector .syms { margin-top:10px; display:flex; flex-wrap:wrap; gap:5px; }
  #inspector .sym { font-size:11px; background:rgba(120,170,255,0.12); color:#b9d4ff; padding:2px 7px; border-radius:6px; font-family:ui-monospace,Menlo,monospace; }
  #legend { position:absolute; left:20px; bottom:20px; display:flex; flex-wrap:wrap; gap:8px; max-width:520px; }
  .pill { font-size:11px; padding:4px 10px; border-radius:999px; background:var(--panel); border:1px solid var(--line); cursor:pointer; color:var(--text); }
  #seedView { position:absolute; inset:0; display:none; align-items:center; justify-content:center; flex-direction:column; }
  #seedCanvas { position:absolute; inset:0; }
  .wishBox { position:relative; z-index:5; margin-top:46vh; display:flex; gap:8px; background:rgba(12,16,28,0.72); border:1px solid rgba(243,200,109,0.28); padding:8px 12px; border-radius:999px; backdrop-filter:blur(14px); width:min(420px,86vw); }
  .wishBox input { flex:1; background:transparent; border:none; outline:none; color:#fff; font-size:14px; padding:4px 8px; }
  .wishBox button { background:var(--gold); color:#0b0e17; border:none; border-radius:999px; padding:7px 16px; font-size:13px; font-weight:600; cursor:pointer; }
  #wishToast { position:relative; z-index:5; margin-top:12px; font-size:12px; color:var(--gold); min-height:18px; opacity:.9; }
</style>
</head>
<body>
<header>
  <div class="brand">XYZ · LIVING ATLAS</div>
  <div class="tabs">
    <button class="tab active" id="btnAtlas">活体代码星图</button>
    <button class="tab" id="btnSeed">极简疗愈种子</button>
  </div>
  <div class="meta" id="metaText"></div>
</header>
<main>
  <canvas id="flowCanvas"></canvas>
  <div id="inspector"></div>
  <div id="legend"></div>
  <div id="seedView">
    <canvas id="seedCanvas"></canvas>
    <div class="wishBox">
      <input id="wishInput" placeholder="写下一句此刻的心愿，放进星愿海..." />
      <button id="wishSend">点亮</button>
    </div>
    <div id="wishToast"></div>
  </div>
</main>
<script>
const DATA = __ATLAS_JSON__;
document.getElementById('metaText').textContent = DATA.files + ' 个器官文件 · ' + DATA.edges + ' 条活体流动边 · ' + DATA.lines + ' 行代码 · ' + DATA.generated;

const COLORS = {
  '中枢 · 总神经':'#f3c86d', '基因 · .xyz':'#7dd3fc', '记忆 · 纳秒存储':'#a78bfa',
  '主权 · 安全免疫':'#34d399', '连接 · 协议路由':'#fb7185', '演化 · 脑与DNA':'#f59e0b',
  '星愿 · 共建':'#f472b6', '现实 · 反馈桥':'#60a5fa'
};
const MODS = Object.keys(COLORS);
let activeMod = null, selected = null;

const RULE_NOTE = '启发式：内聚≥50%记晶格紧实，20%–50%记互助桥梁，其余待收束（单文件有跨群边记紧实，≤4 个文件有跨群边记桥梁）；只是边数统计，不是质量评分';
const STATUS_META = {
  crystal: { color:'#34d399', label:'晶格紧实' },
  bridge:  { color:'#7dd3fc', label:'互助桥梁' },
  diffuse: { color:'#fbbf24', label:'待收束' }
};
const CLUSTER_MAP = {};
(DATA.clusters || []).forEach(c => { CLUSTER_MAP[c.name] = c; });

const legend = document.getElementById('legend');
MODS.forEach(m => {
  const c = CLUSTER_MAP[m];
  const st = c ? (STATUS_META[c.status] || STATUS_META.bridge) : null;
  const el = document.createElement('div');
  el.className = 'pill';
  if (c) {
    el.title = st.label + ' · 内聚 ' + Math.round(c.cohesion * 100) + '% · 群内 ' + c.internal_edges + ' 边 · 跨群 ' + c.external_edges + ' 边 · 孤立 ' + c.isolated_files + ' 文件\n' + RULE_NOTE;
  }
  el.innerHTML = '<span style="color:'+COLORS[m]+'">●</span> ' + m + (c ? ' <span style="color:'+st.color+';font-size:10px">'+Math.round(c.cohesion*100)+'%</span>' : '');
  el.onclick = () => { activeMod = activeMod === m ? null : m; };
  legend.appendChild(el);
});

const fc = document.getElementById('flowCanvas'), fctx = fc.getContext('2d');
let W = 0, H = 0, pos = {};
function layout() {
  W = fc.width = fc.clientWidth * devicePixelRatio;
  H = fc.height = fc.clientHeight * devicePixelRatio;
  fctx.setTransform(devicePixelRatio, 0, 0, devicePixelRatio, 0, 0);
  const w = fc.clientWidth, h = fc.clientHeight, cx = w/2, cy = h/2;
  const R = Math.min(w, h) * 0.37;
  const ringMods = MODS.filter(m => m !== '中枢 · 总神经');
  const buckets = {}; ringMods.forEach(m => buckets[m] = []);
  DATA.nodes.forEach(n => {
    if (n.is_apex) { pos[n.id] = {x:cx, y:cy, r:16, n}; }
    else (buckets[n.module] || buckets['现实 · 反馈桥']).push(n);
  });
  ringMods.forEach((m, mi) => {
    const arr = buckets[m], baseA = (mi / ringMods.length) * Math.PI * 2 - Math.PI/2;
    const span = (Math.PI * 2 / ringMods.length) * 0.78;
    arr.forEach((n, i) => {
      const t = arr.length === 1 ? 0.5 : i / (arr.length - 1);
      const a = baseA - span/2 + t * span;
      const rr = R * (0.76 + (i % 2) * 0.24);
      pos[n.id] = { x: cx + Math.cos(a)*rr, y: cy + Math.sin(a)*rr, r: Math.min(12, 5 + Math.sqrt(n.down_count+1)*1.7), n };
    });
  });
}
window.addEventListener('resize', () => { layout(); resizeSeed(); });
layout();

const pulses = DATA.links.map((e, i) => ({ e, t: (i * 0.137) % 1, sp: 0.0025 + (i % 5)*0.0006 }));
function drawFlow() {
  const w = fc.clientWidth, h = fc.clientHeight;
  fctx.clearRect(0, 0, w, h);
  const byModPos = {};
  Object.values(pos).forEach(p => { if (!p.n.is_apex) (byModPos[p.n.module] = byModPos[p.n.module] || []).push(p); });
  Object.keys(byModPos).forEach(m => {
    const arr = byModPos[m]; if (arr.length < 2) return;
    const c = CLUSTER_MAP[m], st = c ? (STATUS_META[c.status] || STATUS_META.bridge) : STATUS_META.bridge;
    let sx = 0, sy = 0; arr.forEach(p => { sx += p.x; sy += p.y; });
    const mx = sx / arr.length, my = sy / arr.length;
    let mr = 24; arr.forEach(p => { mr = Math.max(mr, Math.hypot(p.x - mx, p.y - my) + p.r + 12); });
    fctx.save();
    fctx.beginPath(); fctx.arc(mx, my, mr, 0, Math.PI * 2);
    fctx.setLineDash([4, 5]);
    fctx.strokeStyle = st.color;
    fctx.globalAlpha = (activeMod && activeMod !== m) ? 0.06 : 0.24;
    fctx.lineWidth = 1.2; fctx.stroke();
    fctx.restore();
  });
  DATA.links.forEach(e => {
    const a = pos[e.from], b = pos[e.to]; if (!a || !b) return;
    const hl = selected && (e.from === selected.id || e.to === selected.id);
    const dim = (activeMod && a.n.module !== activeMod && b.n.module !== activeMod) || (selected && !hl);
    fctx.beginPath();
    fctx.moveTo(a.x, a.y);
    fctx.quadraticCurveTo((a.x+b.x)/2, (a.y+b.y)/2 - 18, b.x, b.y);
    fctx.strokeStyle = hl ? 'rgba(243,200,109,0.75)' : dim ? 'rgba(255,255,255,0.03)' : 'rgba(148,180,255,0.14)';
    fctx.lineWidth = hl ? 1.8 : 0.9;
    fctx.stroke();
  });
  for (let i = pulses.length - 1; i >= 0; i--) {
    const p = pulses[i];
    p.t += p.sp;
    if (p.t >= 1) {
      if (p.once) { pulses.splice(i, 1); continue; }
      p.t = p.t % 1;
    }
    const a = pos[p.e.from], b = pos[p.e.to]; if (!a || !b) continue;
    if (activeMod && a.n.module !== activeMod && b.n.module !== activeMod) continue;
    const u = 1 - p.t, mx = (a.x+b.x)/2, my = (a.y+b.y)/2 - 18;
    const x = u*u*a.x + 2*u*p.t*mx + p.t*p.t*b.x;
    const y = u*u*a.y + 2*u*p.t*my + p.t*p.t*b.y;
    fctx.beginPath(); fctx.arc(x, y, p.once ? 3.5 : 2, 0, Math.PI*2);
    fctx.fillStyle = p.once ? '#fde047' : (COLORS[a.n.module] || '#fff'); fctx.fill();
  }
  Object.values(pos).forEach(p => {
    const dim = activeMod && p.n.module !== activeMod && !p.n.is_apex;
    fctx.beginPath(); fctx.arc(p.x, p.y, p.r, 0, Math.PI*2);
    fctx.fillStyle = COLORS[p.n.module] || '#fff';
    fctx.globalAlpha = dim ? 0.18 : 0.92; fctx.fill(); fctx.globalAlpha = 1;
    if (selected && selected.id === p.n.id) {
      fctx.strokeStyle = '#fff'; fctx.lineWidth = 2; fctx.stroke();
    }
    if (p.n.is_apex || p.n.down_count >= 3 || (selected && selected.id === p.n.id)) {
      fctx.font = '11px -apple-system,sans-serif';
      fctx.fillStyle = dim ? 'rgba(255,255,255,0.2)' : '#e6eeff';
      fctx.fillText(p.n.id.replace('.go',''), p.x + p.r + 5, p.y + 4);
    }
  });
  requestAnimationFrame(drawFlow);
}
drawFlow();

fc.onclick = ev => {
  const rect = fc.getBoundingClientRect(), mx = ev.clientX - rect.left, my = ev.clientY - rect.top;
  let hit = null;
  Object.values(pos).forEach(p => { if (Math.hypot(p.x-mx, p.y-my) <= p.r + 6) hit = p.n; });
  selected = hit;
  const ins = document.getElementById('inspector');
  if (!hit) { ins.style.display = 'none'; return; }
  ins.style.display = 'block';
  const cl = CLUSTER_MAP[hit.module];
  const st = cl ? (STATUS_META[cl.status] || STATUS_META.bridge) : null;
  const clLine = cl ? '<br/>群体形态：<span style="color:'+st.color+'">'+st.label+'</span>（内聚 '+Math.round(cl.cohesion*100)+'% · 群内 '+cl.internal_edges+' / 跨群 '+cl.external_edges+'）<br/><span style="opacity:.7;font-size:11px">'+RULE_NOTE+'</span>' : '';
  ins.innerHTML = '<h3>'+hit.id+'</h3><div class="badge" style="color:'+(COLORS[hit.module]||'#fff')+'">'+hit.module+'</div>'
    + '<div class="kv">代码行数：'+hit.lines+' 行<br/>函数数量：'+hit.funcs+' 个<br/>依赖上游：'+hit.up_count+' 个器官<br/>支撑下游：'+hit.down_count+' 个器官'+clLine+'</div>'
    + '<div class="syms">' + (hit.exports||[]).map(s => '<span class="sym">'+s+'</span>').join('') + '</div>';
};

// Tab 2: Golden-angle 137.508° Breathing Healing Seed (16.18s cycle)
const sc = document.getElementById('seedCanvas'), sctx = sc.getContext('2d');
let wishes = [];
function resizeSeed() {
  sc.width = sc.clientWidth * devicePixelRatio; sc.height = sc.clientHeight * devicePixelRatio;
  sctx.setTransform(devicePixelRatio, 0, 0, devicePixelRatio, 0, 0);
}
resizeSeed();
function drawSeed(ts) {
  const w = sc.clientWidth, h = sc.clientHeight;
  sctx.clearRect(0, 0, w, h);
  const breath = 0.5 + 0.5 * Math.sin((ts / 1000) * (Math.PI * 2 / 16.18));
  const cx = w/2, cy = h*0.42, golden = 137.508 * Math.PI / 180;
  const count = 233 + wishes.length * 13;
  for (let n = 1; n <= count; n++) {
    const r = Math.sqrt(n) * (7.5 + breath * 2.2);
    const a = n * golden + ts * 0.00012;
    const x = cx + Math.cos(a)*r, y = cy + Math.sin(a)*r;
    sctx.beginPath(); sctx.arc(x, y, 1.5 + (n % 3 === 0 ? 1.0 : 0) + breath*0.6, 0, Math.PI*2);
    sctx.fillStyle = n > 233 ? 'rgba(255,214,120,0.92)' : 'rgba(180,210,255,'+(0.25 + 0.45*breath)+')';
    sctx.fill();
  }
  requestAnimationFrame(drawSeed);
}
requestAnimationFrame(drawSeed);

document.getElementById('wishSend').onclick = () => {
  const inp = document.getElementById('wishInput'), v = inp.value.trim();
  if (!v) return;
  wishes.push(v); inp.value = '';
  document.getElementById('wishToast').textContent = '已化作 13 粒新光点融入黄金螺旋（共 ' + wishes.length + ' 条星愿）';
};

document.getElementById('btnAtlas').onclick = () => {
  document.getElementById('btnAtlas').classList.add('active'); document.getElementById('btnSeed').classList.remove('active');
  document.getElementById('seedView').style.display = 'none'; fc.style.display = 'block'; legend.style.display = 'flex';
};
document.getElementById('btnSeed').onclick = () => {
  document.getElementById('btnSeed').classList.add('active'); document.getElementById('btnAtlas').classList.remove('active');
  document.getElementById('seedView').style.display = 'flex'; fc.style.display = 'none'; legend.style.display = 'none'; document.getElementById('inspector').style.display = 'none';
  resizeSeed();
};
</script>
</body>
</html>`
