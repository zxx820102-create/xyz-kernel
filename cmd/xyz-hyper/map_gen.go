package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

type ringSummary struct {
	Label string
	Files []string
	Lines int
}

func generateLiveArchitectureMap(dirs []string, outHTML string) {
	var rings []ringSummary
	grandFiles := 0
	grandLines := 0

	for _, d := range dirs {
		label := filepath.Base(filepath.Clean(d))
		if label == "." {
			if wd, err := os.Getwd(); err == nil {
				label = filepath.Base(wd)
			}
		}
		rs := ringSummary{Label: label}
		_ = filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
			if err != nil || info == nil {
				return nil
			}
			if info.IsDir() {
				base := info.Name()
				if base == "bin" || base == ".git" || base == "node_modules" || strings.HasPrefix(base, "snap-") {
					return filepath.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(d, p)
			if err != nil {
				return nil
			}
			canon := filepath.ToSlash(rel)
			if strings.HasSuffix(canon, ".xyz") || canon == filepath.Base(outHTML) {
				return nil
			}
			if strings.HasSuffix(canon, ".go") || strings.HasSuffix(canon, ".rs") || strings.HasSuffix(canon, ".py") || strings.HasSuffix(canon, ".md") || strings.HasSuffix(canon, ".html") {
				raw, _ := os.ReadFile(p)
				lines := strings.Count(string(raw), "\n") + 1
				rs.Lines += lines
				rs.Files = append(rs.Files, fmt.Sprintf("%s (%d 行)", canon, lines))
			}
			return nil
		})
		sort.Strings(rs.Files)
		grandFiles += len(rs.Files)
		grandLines += rs.Lines
		rings = append(rings, rs)
	}

	tmp, _ := os.MkdirTemp("", "xyz-map-probe-*")
	defer os.RemoveAll(tmp)
	cal, _ := core.ProbeHostHardwareLive(tmp)

	var ringSections strings.Builder
	// Auto-classify ALL Go files across all scanned rings into the 6 Canonical Permanent Modules!
	modBuckets := map[core.CanonicalModule][]string{}
	for _, r := range rings {
		for _, f := range r.Files {
			nameOnly := strings.SplitN(f, " (", 2)[0]
			if strings.HasSuffix(nameOnly, ".go") && !strings.HasSuffix(nameOnly, "_test.go") {
				m := core.ClassifyFileToCanonicalModule(nameOnly)
				modBuckets[m] = append(modBuckets[m], r.Label+"/"+f)
			}
		}
	}
	modOrder := []core.CanonicalModule{core.ModStorage, core.ModFormat, core.ModCrypto, core.ModNet, core.ModLife, core.ModCommons}
	ringSections.WriteString("<div class=\"ring-block\"><h3>六大永久核心模块自动归类（打破文件夹碎片）</h3><div class=\"scale-bar\">")
	for _, m := range modOrder {
		ringSections.WriteString(fmt.Sprintf("<div class=\"step\"><b>%s</b>共 %d 个活跃 Go 源码文件</div>", html.EscapeString(string(m)), len(modBuckets[m])))
	}
	ringSections.WriteString("</div></div>\n")

	for _, r := range rings {
		ringSections.WriteString(fmt.Sprintf("<div class=\"ring-block\"><h3>%s <span class=\"rmeta\">%d 个文件 · %d 行</span></h3><div class=\"tags\">",
			html.EscapeString(r.Label), len(r.Files), r.Lines))
		for _, f := range r.Files {
			ringSections.WriteString("<span class=\"tag\" data-f=\"" + html.EscapeString(strings.ToLower(r.Label+"/"+f)) + "\">" + html.EscapeString(f) + "</span>\n")
		}
		ringSections.WriteString("</div></div>\n")
	}

	nowStr := time.Now().Format("2006-01-02 15:04:05 MST")
	doc := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ 主权生命操作系统 · 全盘三环实时地图</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif; background:#060a12; color:#e6edf3; padding:26px; line-height:1.55; }
  .wrap { max-width:1180px; margin:0 auto; }
  header { display:flex; flex-wrap:wrap; justify-content:space-between; align-items:flex-end; gap:12px; border-bottom:1px solid #1e293b; padding-bottom:16px; margin-bottom:22px; }
  h1 { margin:0; font-size:24px; background:linear-gradient(90deg,#60a5fa,#a78bfa,#34d399,#fbbf24); -webkit-background-clip:text; -webkit-text-fill-color:transparent; }
  .meta { font-size:13px; color:#94a3b8; }
  .kpi { display:grid; grid-template-columns:repeat(auto-fit,minmax(175px,1fr)); gap:12px; margin-bottom:22px; }
  .kbox { background:#0f172a; border:1px solid #1e293b; border-radius:12px; padding:14px; }
  .kval { font-size:20px; font-weight:700; color:#34d399; }
  .kname { font-size:12px; color:#94a3b8; margin-top:4px; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(330px,1fr)); gap:18px; margin-bottom:22px; }
  .card { background:#0f172a; border:1px solid #1e293b; border-radius:14px; padding:18px; margin-bottom:18px; }
  .card h2 { margin:0 0 12px; font-size:16px; color:#93c5fd; }
  .nest { border:1px solid #334155; border-radius:12px; padding:11px; margin-top:8px; background:rgba(15,23,42,.65); }
  .nest.l5 { border-color:#34d399; background:rgba(16,185,129,.08); }
  .nest.l4 { border-color:#60a5fa; background:rgba(59,130,246,.08); }
  .nest.l3 { border-color:#a78bfa; background:rgba(139,92,246,.08); }
  .nest.l2 { border-color:#f59e0b; background:rgba(245,158,11,.06); }
  .lbl { font-weight:700; font-size:13px; margin-bottom:4px; }
  .desc { font-size:12px; color:#cbd5e1; }
  .rule-box { display:grid; grid-template-columns:1fr 1fr; gap:12px; }
  .in-box { background:rgba(16,185,129,.07); border:1px solid #10b981; border-radius:10px; padding:12px; font-size:12px; }
  .out-box { background:rgba(239,68,68,.07); border:1px solid #ef4444; border-radius:10px; padding:12px; font-size:12px; }
  .scale-bar { display:flex; flex-wrap:wrap; gap:8px; margin-top:8px; }
  .step { flex:1; min-width:130px; background:#111c33; border:1px solid #263554; border-radius:10px; padding:10px; font-size:12px; }
  .step b { display:block; color:#fbbf24; margin-bottom:3px; }
  .search { width:100%%; padding:10px 14px; border-radius:10px; border:1px solid #334155; background:#090e1a; color:#e6edf3; font-size:14px; margin-bottom:14px; }
  .ring-block { margin-bottom:16px; padding-bottom:12px; border-bottom:1px solid #1e293b; }
  .ring-block:last-child { border-bottom:none; }
  .ring-block h3 { margin:0 0 8px; font-size:14px; color:#fbbf24; }
  .rmeta { font-weight:400; font-size:12px; color:#94a3b8; margin-left:8px; }
  .tags { display:flex; flex-wrap:wrap; gap:7px; }
  .tag { font-size:12px; background:#1e293b; color:#e2e8f0; padding:3px 9px; border-radius:999px; border:1px solid #334155; }
  .tag.hide { display:none; }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div>
      <h1>XYZ 主权生命操作系统 · 全盘三环实时全景图</h1>
      <div class="meta">已合并扫描：现役主线核心（xyz-one）＋ 高速自驱新核 ＋ 后量子与契约安全器官</div>
    </div>
    <div class="meta">实时生成：%s ｜ 宿主：%s/%s (%d 核)</div>
  </header>

  <div class="kpi">
    <div class="kbox"><div class="kval">%d 文件 / %d 行</div><div class="kname">全盘三环活跃代码总规模</div></div>
    <div class="kbox"><div class="kval">%d 个模块环</div><div class="kname">主线＋新核＋安全器官</div></div>
    <div class="kbox"><div class="kval">%.1f ns / %.1f ns</div><div class="kname">缓存行计数 / 无锁 CAS（活检）</div></div>
    <div class="kbox"><div class="kval">%.1f ns</div><div class="kname">零拷贝 mmap 查盘（活检）</div></div>
    <div class="kbox"><div class="kval">4 语言互通</div><div class="kname">Go = Python = Rust = 浏览器 JS</div></div>
  </div>

  <div class="card">
    <h2>一、什么放进来、什么绝不放进来？（清晰边界，绝不混成一锅粥）</h2>
    <div class="rule-box">
      <div class="in-box"><b>放进来（活体源码与规范）</b><br/>① 现役主线 <code>xyz-one</code>（13,641 行：疗愈、愿海、检索、器官、仿真、审计）<br/>② 高速新核 <code>nanosec-core</code>（.xyz v2.0、16分片压缩活库、LayerFS+、NSGA-II、X25519+GF256 传输、活态执行、主权同意、智慧因果图）<br/>③ 契约与后量子器官（33/33 信封、多进程卡池、防复用后量子签名、加密钥匙库）</div>
      <div class="out-box"><b>绝不放进来（严格隔离）</b><br/>① 运行期用户数据与日志（放独立数据目录或 .xyz 胶囊，程序与数据分离）<br/>② 编译产物 <code>bin/</code> 与历史快照 <code>snap-*</code>（可随时重建，不混进源码）<br/>③ 历史归档与废弃旧版（移入回收归档目录，不污染现役）<br/>④ 一切私人原话、密钥、本机路径（<code>xyz audit</code> 0 泄露硬闸拦截）</div>
    </div>
  </div>

  <div class="card">
    <h2>二、从 1 纳秒到 138 亿年：全尺度时空连接全景</h2>
    <div class="scale-bar">
      <div class="step"><b>10⁻⁹ 秒 · 芯片尺度</b>128B 缓存行 7ns、无锁 CAS 8ns、0 分配检索 38ns</div>
      <div class="step"><b>10⁻⁴ 秒 · 硬盘尺度</b>10万条 mmap 冷启 69µs、16分片冷启 418µs、活态恢复 102µs</div>
      <div class="step"><b>10⁻¹ 秒 · 行星尺度</b>X25519 前向保密 + GF(256) 33%% 丢包 0-RTT + 默克尔省 5391 倍</div>
      <div class="step"><b>10⁷ 秒 · 个人与社会</b>1000 代理 CoW 隔离、主权同意级联撤销、不崩原子热升级</div>
      <div class="step"><b>10¹⁷ 秒 · 138 亿年文明</b>.xyz v2.0 四语互认基因、自愈因果智慧图谱、星际疗愈</div>
    </div>
  </div>

  <div class="grid">
    <div class="card">
      <h2>三、网络协议层层嵌套（为什么套在 UDP 上）</h2>
      <div class="nest l2">
        <div class="lbl">物理层 + IP 层（全球光纤 / Wi-Fi / 卫星）</div>
        <div class="nest l3">
          <div class="lbl">UDP 套接字（全球路由器原生放行、不卡队头）</div>
          <div class="nest l4">
            <div class="lbl">XYZ-Net 装甲（X25519 前向保密 + 抗重放 + GF(256) 纠删码 + 默克尔差异）</div>
            <div class="nest l5">
              <div class="lbl">上层应用（.xyz 胶囊同步 / 本机 SOCKS5 / 多代理联邦 / 星际疗愈）</div>
            </div>
          </div>
        </div>
      </div>
    </div>
    <div class="card">
      <h2>四、我们现在处于“更大整体”的哪一层？</h2>
      <div class="desc">
        <p><b>已完成（第 1–3 层地基）</b>：单机极限存储、四语言 .xyz 基因格式、安全密码学与不崩自演化内核。</p>
        <p><b>正在打通（第 4 层联结）</b>：把主线 <code>xyz-one</code> 与新核合二为一，并在真实跨机/VPS/Windows/手机间形成长期在线联邦。</p>
        <p><b>更大的未来（第 5–6 层文明本身）</b>：让 83 亿人用最自然的多感官入口（声音、光、故事、工具）参与进来，把全人类各学科、各行业、过去与未来的智慧与疗愈汇进同一张活体因果网。</p>
      </div>
    </div>
  </div>

  <div class="card">
    <h2>五、全盘三环实时文件浏览器（输入关键词即时筛选 %d 个文件）</h2>
    <input class="search" id="q" placeholder="输入关键词实时筛选（例如：heal、mmap、pq、consent、find、udp、rust）..." />
    %s
  </div>
</div>
<script>
const q = document.getElementById('q');
const tags = [...document.querySelectorAll('.tag')];
q.addEventListener('input', () => {
  const v = q.value.trim().toLowerCase();
  for (const t of tags) {
    t.classList.toggle('hide', v !== '' && !t.dataset.f.includes(v));
  }
});
</script>
</body>
</html>`,
		nowStr, runtime.GOOS, runtime.GOARCH, runtime.NumCPU(),
		grandFiles, grandLines, len(rings),
		cal.ProbedCounterNS, cal.ProbedCASNS, cal.ProbedMmapNS,
		grandFiles, ringSections.String(),
	)

	if err := os.WriteFile(outHTML, []byte(doc), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write map failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("GENERATED FULL 3-RING ARCHITECTURE MAP: %s (%d rings, %d files, %d lines)\n", outHTML, len(rings), grandFiles, grandLines)
}
