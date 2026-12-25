package main

// 页面上的话都是候选措辞，待主人定（标明「已定稿」的除外）。面板的脚本在 heal_portal_panel.go，英文在 heal_portal_en.go。
const healingPortalHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ · 一颗种子 · 星愿海</title>
<style>
  *{box-sizing:border-box}
  [hidden]{display:none!important}
  html,body{margin:0;height:100%;background:#04060d;color:#eef2ff;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",sans-serif;overflow:hidden}
  canvas{position:fixed;inset:0;width:100%;height:100%}
  .topbar{position:fixed;top:14px;left:50%;transform:translateX(-50%);width:min(680px,94vw);display:flex;justify-content:space-between;align-items:center;gap:8px;z-index:3;pointer-events:none}
  .topbar>*{pointer-events:auto}
  .pill{background:rgba(12,17,30,.72);backdrop-filter:blur(14px);border:1px solid rgba(255,255,255,.12);border-radius:999px;padding:6px 12px;font-size:12px;color:#cbd5e1;display:inline-flex;align-items:center;gap:8px}
  .btn-soft{background:rgba(12,17,30,.76);color:#e2e8f0;border:1px solid rgba(255,255,255,.16);border-radius:999px;padding:6px 12px;font-size:12px;cursor:pointer;text-decoration:none}
  .btn-soft:hover{border-color:rgba(251,191,36,.5);color:#fde68a}
  .drawer{position:fixed;top:58px;left:50%;transform:translateX(-50%);width:min(680px,94vw);max-height:calc(100vh - 235px);background:rgba(9,14,26,.88);backdrop-filter:blur(18px);border:1px solid rgba(255,255,255,.13);border-radius:16px;padding:14px;z-index:3;display:none;flex-direction:column;gap:10px;overflow-y:auto}
  .drawer.open{display:flex}
  .drawer-tabs{display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;border-bottom:1px solid rgba(255,255,255,.08);padding-bottom:8px}
  .tab-group{display:flex;gap:6px}
  .tab{background:transparent;color:#94a3b8;border:1px solid rgba(255,255,255,.12);border-radius:999px;padding:4px 11px;font-size:12px;cursor:pointer}
  .tab.active{background:rgba(251,191,36,.16);border-color:rgba(251,191,36,.45);color:#fde68a}
  .hint{font-size:12px;color:#94a3b8;line-height:1.5;margin-bottom:8px}
  .list{display:flex;flex-direction:column;gap:8px}
  .card{background:rgba(18,26,46,.78);border:1px solid rgba(255,255,255,.09);border-radius:12px;padding:10px 12px;display:flex;flex-direction:column;gap:7px}
  .card-meta{display:flex;justify-content:space-between;align-items:center;gap:8px;font-size:11px;color:#94a3b8;flex-wrap:wrap}
  .card-text{font-size:13.5px;line-height:1.55;color:#f1f5f9;white-space:pre-wrap;word-break:break-word}
  .card-actions{display:flex;gap:6px;flex-wrap:wrap;align-items:center}
  .btn-mini{background:rgba(255,255,255,.06);color:#cbd5e1;border:1px solid rgba(255,255,255,.12);border-radius:8px;padding:4px 9px;font-size:11.5px;cursor:pointer}
  .btn-mini:hover{border-color:rgba(251,191,36,.45);color:#fde68a}
  .btn-mini.danger:hover{border-color:rgba(248,113,113,.55);color:#fca5a5}
  .inline-form{display:flex;gap:6px;flex-wrap:wrap;align-items:center}
  .inline-input{background:rgba(4,6,13,.7);border:1px solid rgba(255,255,255,.14);border-radius:8px;color:#f8fafc;font-size:12px;padding:5px 8px;outline:none}
  .warn{color:#fcd34d}
  .badge-ok{color:#5eead4;background:rgba(94,234,212,.12);border-radius:999px;padding:2px 8px}
  .empty{font-size:12.5px;color:#94a3b8;text-align:center;padding:16px 8px}
  .dock{position:fixed;left:50%;bottom:22px;transform:translateX(-50%);width:min(520px,94vw);display:flex;flex-direction:column;gap:8px;z-index:2}
  .row{display:flex;align-items:center;gap:8px;background:rgba(12,17,30,.78);backdrop-filter:blur(16px);border:1px solid rgba(255,255,255,.14);border-radius:999px;padding:6px 8px 6px 16px;transition:border-color .25s,box-shadow .25s}
  .row:focus-within{border-color:rgba(251,191,36,.52);box-shadow:0 0 24px rgba(251,191,36,.12)}
  .row input{flex:1;min-width:0;background:transparent;border:none;color:#f8fafc;font-size:14px;outline:none}
  .char-cnt{font-size:11px;color:#64748b;font-variant-numeric:tabular-nums;white-space:nowrap}
  .char-cnt.warn{color:#fbbf24}
  .btn-gold{background:linear-gradient(135deg,#fbbf24,#f59e0b);color:#111827;border:none;border-radius:999px;padding:8px 16px;font-weight:600;cursor:pointer;font-size:13px;transition:opacity .2s,transform .15s}
  .btn-gold:disabled{opacity:.55;cursor:wait}
  .btn-gold:active:not(:disabled){transform:scale(.97)}
  .breath-cue{text-align:center;font-size:11.5px;color:rgba(226,232,240,.58);letter-spacing:.18em;transition:opacity .6s}
  .vis-hint{text-align:center;font-size:11px;color:#64748b;min-height:15px}
  .opts{display:flex;justify-content:center;gap:14px;font-size:12px;color:#94a3b8;flex-wrap:wrap}
  .opts label{cursor:pointer;display:flex;align-items:center;gap:5px}
  .wait{text-align:center;font-size:12px;color:#94a3b8;letter-spacing:.03em}
  .note{text-align:center;font-size:12px;color:#fcd34d;min-height:18px}
  .sound{background:transparent;color:#94a3b8;border:1px solid rgba(255,255,255,.14);border-radius:999px;padding:3px 10px;font-size:11px;font-weight:400;cursor:pointer}
  @media (max-width:520px){.topbar{top:10px}.drawer{top:54px;padding:11px}.dock{bottom:14px}.btn-gold{padding:8px 13px}}
</style>
</head>
<body>
<canvas id="c"></canvas>

<div class="topbar">
  <span class="pill" id="seaStat">正在读取…</span>
  <div style="display:flex;gap:6px;flex-wrap:wrap">
    <button class="btn-soft" id="btnToggleDrawer" type="button">查看心愿与互助</button>
    <a class="btn-soft" href="/api/export.xyz" download="public-sea.xyz">下载公开的愿</a>
    <button class="btn-soft" id="langBtn" type="button" onclick="switchLang()">English</button>
  </div>
</div>

<section class="drawer" id="drawer" aria-label="心愿与互助">
  <div class="drawer-tabs">
    <div class="tab-group">
      <button class="tab active" data-panel="panelWishes" type="button">公开的愿</button>
      <button class="tab" data-panel="panelPrivate" type="button">只给自己的愿</button>
      <button class="tab" data-panel="panelOffer" type="button">我能帮什么</button>
    </div>
    <button class="btn-mini" id="btnRefresh" type="button">刷新</button>
  </div>

  <div id="panelWishes">
    <div class="hint">能打开这个页面的人，都能确认或撤回公开的愿。帮忙的人的名字是自己填的，没有核实。</div>
    <div class="list" id="wishCards"></div>
  </div>
  <div id="panelPrivate" hidden>
    <div class="hint">只有写下它的这个浏览器看得到。以前写的，或换过浏览器的，在运行程序的电脑上用终端看：xyz-hyper heal --list-private</div>
    <div class="list" id="privateCards"></div>
  </div>

  <form id="panelOffer" hidden>
    <div class="hint">写下名字，愿意帮忙的话就登记一下。不算积分，不排名。程序关掉以后要重新登记。</div>
    <div class="inline-form">
      <input class="inline-input" id="offerHelper" placeholder="你的名字或称呼" maxlength="64" style="flex:1" />
      <input id="offerTag" type="hidden" value="healing/wish" />
      <input class="inline-input" id="offerCap" type="number" min="1" max="100" value="1" style="width:70px" title="能帮几次" aria-label="能帮几次" />
      <button class="btn-gold" type="submit" style="padding:6px 14px;font-size:12px">登记</button>
    </div>
    <div class="note" id="offerNote" style="text-align:left"></div>
  </form>
</section>

<div class="dock">
  <div class="breath-cue" id="breathCue" aria-hidden="true">缓缓吸气</div>
  <div class="wait" id="cosmosAnchor" style="color:#fde68a;display:none"></div>
  <form class="row" id="f">
    <input id="txt" data-draft placeholder="写下一个心愿，化作一粒光…" maxlength="500" autocomplete="off" aria-label="写下一个心愿（最多 500 字）" />
    <span class="char-cnt" id="charCnt" aria-hidden="true">0/500</span>
    <button class="btn-gold" id="btnWishSubmit" type="submit">许愿</button>
  </form>
  <div class="note" id="note" role="status" aria-live="polite"></div>
  <div class="wait" id="wait"></div>
  <div class="opts">
    <label><input type="radio" name="vis" value="pub" checked /> 放进星愿海</label>
    <label><input type="radio" name="vis" value="priv" /> 只给自己</label>
    <button class="sound" id="btnBday" type="button" title="只存在这个浏览器里，不会上传">我的生日</button>
    <button class="sound" id="snd" type="button">432Hz 轻音：关</button>
  </div>
  <div class="vis-hint" id="visHint">当前：放进星愿海，能打开这个页面的人都看得到、都能回应</div>
  <div class="inline-form" id="bdayBar" style="display:none;justify-content:center">
    <input class="inline-input" id="bdayInput" type="date" aria-label="出生日期（只存在这个浏览器里）" />
    <button class="btn-mini" id="btnBdaySave" type="button">记下</button>
    <button class="btn-mini danger" id="btnBdayClear" type="button">清除</button>
  </div>
</div>

<script>` + healPortalEN + uiLangJS + `
const c = document.getElementById('c'), ctx = c.getContext('2d');
let W, H, stars = 180, currentWishes = [];
function resize(){ W = c.width = innerWidth*devicePixelRatio; H = c.height = innerHeight*devicePixelRatio; }
addEventListener('resize', resize); resize();

const GOLDEN_ANGLE = 137.508 * Math.PI / 180;
const CYCLE = 16.18;
const REDUCE_MOTION = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
const breathCueEl = document.getElementById('breathCue');
let lastCue = '';
function breathPhaseText(t){
  const p = t % CYCLE;
  if (p < 2.36) return '轻轻吸气';
  if (p < 6.18) return '缓缓呼出';
  if (p < 10.0) return '深深吸气';
  return '慢慢放松';
}
function breathScale(t){
  const p = t % CYCLE;
  if (p < 2.36) return 0.92 + 0.08 * (p/2.36);
  if (p < 6.18) return 1.00 - 0.08 * ((p-2.36)/3.82);
  if (p < 10.0) return 0.92 + 0.14 * ((p-6.18)/3.82);
  return 1.06 - 0.14 * ((p-10.0)/6.18);
}

function draw(ms){
  const t = REDUCE_MOTION ? 3.0 : ms / 1000, sc = breathScale(t);
  ctx.fillStyle = REDUCE_MOTION ? '#04060d' : 'rgba(4,6,13,0.22)';
  ctx.fillRect(0,0,W,H);
  const cx = W/2, cy = H*0.44, step = Math.min(W,H)*0.022*sc;
  const neb = ctx.createRadialGradient(cx, cy, 0, cx, cy, Math.min(W,H)*0.48*sc);
  neb.addColorStop(0, 'rgba(251,191,36,0.075)');
  neb.addColorStop(0.5, 'rgba(56,189,248,0.032)');
  neb.addColorStop(1, 'rgba(4,6,13,0)');
  ctx.fillStyle = neb;
  ctx.fillRect(0,0,W,H);
  for (let n=1; n<=stars; n++){
    const a = n * GOLDEN_ANGLE + t*0.03;
    const r = Math.sqrt(n) * step;
    const x = cx + Math.cos(a)*r, y = cy + Math.sin(a)*r;
    const hue = 38 + (n%45)*0.6;
    const sz = (1.6 + (n%5)*0.45) * devicePixelRatio * sc;
    const alpha = 0.35 + 0.45*Math.sin(t*0.6 + n*0.15);
    ctx.beginPath();
    ctx.fillStyle = 'hsla('+hue+',90%,72%,'+alpha+')';
    ctx.arc(x,y,sz,0,Math.PI*2);
    ctx.fill();
    if (n % 17 === 0) {
      ctx.beginPath();
      ctx.fillStyle = 'hsla('+hue+',95%,78%,'+(alpha*0.18)+')';
      ctx.arc(x,y,sz*2.8,0,Math.PI*2);
      ctx.fill();
    }
  }
  if (REDUCE_MOTION) {
    if (breathCueEl) breathCueEl.textContent = tr('静谧星海');
    return;
  }
  const cue = breathPhaseText(t);
  if (breathCueEl && cue !== lastCue) { breathCueEl.textContent = tr(cue); lastCue = cue; }
  requestAnimationFrame(draw);
}
requestAnimationFrame(draw);

function esc(s){
  return String(s == null ? '' : s).replace(/[&<>"']/g, m => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]));
}

` + healPanelJS + `
const txtEl = document.getElementById('txt');
const charCntEl = document.getElementById('charCnt');
function syncCharCnt(){
  const n = Array.from(txtEl.value).length;
  charCntEl.textContent = n + '/500';
  charCntEl.classList.toggle('warn', n >= 450);
}
txtEl.addEventListener('input', syncCharCnt);
document.querySelectorAll('input[name="vis"]').forEach(el => {
  el.addEventListener('change', () => {
    const pub = document.querySelector('input[name="vis"]:checked').value === 'pub';
    document.getElementById('visHint').textContent = tr(pub
      ? '当前：放进星愿海，能打开这个页面的人都看得到、都能回应'
      // 措辞已定稿（私密愿边界说明）
      : '当前：私密愿不进入星愿海，只会交给运行这个页面的程序保存；开了局域网模式时，那个程序可能在另一台机器上，而且是明文传输');
  });
});

document.getElementById('f').onsubmit = async (e) => {
  e.preventDefault();
  const inp = txtEl, note = document.getElementById('note'), btn = document.getElementById('btnWishSubmit'), text = inp.value.trim();
  if (!text) return;
  const pub = document.querySelector('input[name="vis"]:checked').value === 'pub';
  btn.disabled = true;
  btn.textContent = tr('寄出中…');
  try {
    const r = await fetch('/api/wish', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({text, public:pub})});
    if (r.ok) {
      inp.value = '';
      syncCharCnt();
      note.textContent = placedNote(r, await r.json(), pub);
      await refresh();
    } else {
      note.textContent = (await errText(r)) || tr('未能收下，请稍后再试。');
    }
  } catch {
    note.textContent = tr('连不上这台电脑上的程序，没能确认这条愿放好。你写的字还在，等程序开起来再点一次。');
  } finally {
    btn.disabled = false;
    btn.textContent = tr('许愿');
  }
};

// 可选本机生日坐标（严格留在 localStorage，绝不上传服务器或进入公开愿海）
const BDAY_KEY = 'xyz_heal_local_bday_v1';
function renderBdayAnchor(){
  const el = document.getElementById('cosmosAnchor');
  let val = '';
  try { val = localStorage.getItem(BDAY_KEY) || ''; } catch {}
  if (!val) { el.style.display = 'none'; return; }
  const parts = val.split('-').map(Number);
  if (parts.length !== 3 || !parts[0]) { el.style.display = 'none'; return; }
  const born = new Date(parts[0], parts[1] - 1, parts[2]);
  const now = new Date();
  const days = Math.floor((now - born) / (24 * 60 * 60 * 10 * 100)) + 1;
  if (days < 1) { el.style.display = 'none'; return; }
  const isToday = (now.getMonth() + 1 === parts[1] && now.getDate() === parts[2]);
  el.textContent = tr(isToday
    ? '138 亿年星尘演化 → 你来到地球的第 {0} 天 · 生日快乐，愿今天你也被温柔接住'
    : '138 亿年星尘演化 → 你来到地球的第 {0} 天', days);
  el.style.display = 'block';
}
renderBdayAnchor();
document.getElementById('btnBday').onclick = () => {
  const bar = document.getElementById('bdayBar');
  const open = bar.style.display === 'none';
  bar.style.display = open ? 'flex' : 'none';
  if (open) { try { document.getElementById('bdayInput').value = localStorage.getItem(BDAY_KEY) || ''; } catch {} }
};
document.getElementById('btnBdaySave').onclick = () => {
  const v = document.getElementById('bdayInput').value;
  if (!v) return;
  try { localStorage.setItem(BDAY_KEY, v); } catch {}
  document.getElementById('bdayBar').style.display = 'none';
  renderBdayAnchor();
};
document.getElementById('btnBdayClear').onclick = () => {
  try { localStorage.removeItem(BDAY_KEY); } catch {}
  document.getElementById('bdayInput').value = '';
  document.getElementById('bdayBar').style.display = 'none';
  renderBdayAnchor();
};

let audioCtx = null, osc = null, gain = null;
document.getElementById('snd').onclick = () => {
  const b = document.getElementById('snd');
  if (!audioCtx) {
    audioCtx = new (window.AudioContext||window.webkitAudioContext)();
    osc = audioCtx.createOscillator(); gain = audioCtx.createGain();
    osc.type = 'sine'; osc.frequency.value = 432;
    gain.gain.value = 0.03;
    osc.connect(gain); gain.connect(audioCtx.destination); osc.start();
    b.textContent = tr('432Hz 轻音：开');
  } else {
    audioCtx.close(); audioCtx = null;
    b.textContent = tr('432Hz 轻音：关');
  }
};
</script>
</body>
</html>`
