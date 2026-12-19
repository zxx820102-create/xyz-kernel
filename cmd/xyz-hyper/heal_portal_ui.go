package main

const healingPortalHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ · 一颗种子 · 星愿海</title>
<style>
  *{box-sizing:border-box}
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
  <span class="pill" id="seaStat">星愿海 · 正在读取</span>
  <div style="display:flex;gap:6px;flex-wrap:wrap">
    <button class="btn-soft" id="btnToggleDrawer" type="button">查看心愿与互助</button>
    <a class="btn-soft" href="/api/export.xyz" download="public-sea.xyz">导出 .xyz</a>
  </div>
</div>

<section class="drawer" id="drawer" aria-label="星愿海互助面板">
  <div class="drawer-tabs">
    <div class="tab-group">
      <button class="tab active" id="tabWishes" type="button">等光的心愿</button>
      <button class="tab" id="tabOffer" type="button">登记我的能力</button>
    </div>
    <button class="btn-mini" id="btnRefresh" type="button">刷新</button>
  </div>

  <div style="font-size:11px;color:#94a3b8;line-height:1.45">说明：确认与撤回均以持本机令牌者身份生效（--lan 下任何持令牌者皆可操作公开愿）；帮助者代号由填写者自填，未经身份核验。</div>
  <div id="panelWishes" class="list"></div>

  <form id="panelOffer" style="display:none;flex-direction:column;gap:8px">
    <div style="font-size:12px;color:#94a3b8">自愿登记你能提供的一点真实帮助（零积分、零榜单，按标签匹配）。</div>
    <div class="inline-form">
      <input class="inline-input" id="offerHelper" placeholder="你的称呼/代号（例如：林安）" maxlength="64" style="flex:1" />
      <input class="inline-input" id="offerTag" value="healing/wish" maxlength="64" style="width:140px" />
      <input class="inline-input" id="offerCap" type="number" min="1" max="100" value="1" style="width:70px" title="可承接次数" />
      <button class="btn-gold" type="submit" style="padding:6px 14px;font-size:12px">登记</button>
    </div>
    <div class="note" id="offerNote" style="text-align:left"></div>
  </form>
</section>

<div class="dock">
  <div class="breath-cue" id="breathCue" aria-hidden="true">缓缓吸气</div>
  <div class="wait" id="cosmosAnchor" style="color:#fde68a;display:none"></div>
  <form class="row" id="f">
    <input id="txt" placeholder="写下一个心愿，化作一粒光…" maxlength="500" autocomplete="off" aria-label="写下一个心愿（最多 500 字）" />
    <span class="char-cnt" id="charCnt" aria-hidden="true">0/500</span>
    <button class="btn-gold" id="btnWishSubmit" type="submit">许愿</button>
  </form>
  <div class="note" id="note" role="status" aria-live="polite"></div>
  <div class="wait" id="wait">还在等的愿：…</div>
  <div class="opts">
    <label><input type="radio" name="vis" value="pub" checked /> 放进星愿海</label>
    <label><input type="radio" name="vis" value="priv" /> 只给自己（加密存盘）</label>
    <button class="sound" id="btnBday" type="button" title="仅存在你的浏览器本地，绝不上传">本机生日坐标</button>
    <button class="sound" id="snd" type="button">432Hz 轻音：关</button>
  </div>
  <div class="vis-hint" id="visHint">当前：放进本机星愿海，可供持本机令牌者查看与互助</div>
  <div class="inline-form" id="bdayBar" style="display:none;justify-content:center">
    <input class="inline-input" id="bdayInput" type="date" aria-label="出生日期（仅存本机）" />
    <button class="btn-mini" id="btnBdaySave" type="button">留在本机</button>
    <button class="btn-mini danger" id="btnBdayClear" type="button">清除</button>
  </div>
</div>

<script>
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
    if (breathCueEl) breathCueEl.textContent = '静谧星海';
    return;
  }
  const cue = breathPhaseText(t);
  if (breathCueEl && cue !== lastCue) { breathCueEl.textContent = cue; lastCue = cue; }
  requestAnimationFrame(draw);
}
requestAnimationFrame(draw);

function esc(s){
  return String(s == null ? '' : s).replace(/[&<>"']/g, m => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]));
}

function renderWishes(){
  const box = document.getElementById('panelWishes');
  const sorted = [...currentWishes].sort((a, b) => (a.fulfilled ? 1 : 0) - (b.fulfilled ? 1 : 0));
  if (!sorted.length) {
    box.innerHTML = '<div class="empty">星愿海里暂时还没有公开心愿。你可以写下一句放进来，或切换私密存盘。</div>';
    return;
  }
  box.innerHTML = sorted.map(w => {
    const status = w.fulfilled
      ? '<span class="badge-ok">持本机令牌者已确认 · 代号：' + esc(w.helper_id || '已回应') + '（自填未核验）</span>'
      : '<span>正在等光</span>';
    const confirmRow = w.fulfilled ? '' :
      '<div class="inline-form" style="margin-top:4px">' +
        '<input class="inline-input" data-helper-for="' + esc(w.id) + '" placeholder="输入回应者代号（自填、未经身份核验）" maxlength="64" style="flex:1" />' +
        '<button class="btn-mini" data-act="match" data-id="' + esc(w.id) + '" type="button">查匹配</button>' +
        '<button class="btn-mini" data-act="confirm" data-id="' + esc(w.id) + '" type="button">确认已帮到</button>' +
      '</div>';
    return '<div class="card">' +
      '<div class="card-meta"><span>#' + esc(w.id) + ' · ' + esc(w.tag || 'healing/wish') + '</span>' + status + '</div>' +
      '<div class="card-text">' + esc(w.description) + '</div>' +
      confirmRow +
      '<div class="card-actions">' +
        '<button class="btn-mini danger" data-act="withdraw" data-id="' + esc(w.id) + '" type="button">撤回此愿</button>' +
      '</div>' +
    '</div>';
  }).join('');
}

async function refresh(){
  try {
    const r = await fetch('/api/wishes');
    if (!r.ok) return;
    const j = await r.json();
    currentWishes = Array.isArray(j.wishes) ? j.wishes : [];
    const pubCount = j.public_count || currentWishes.length;
    const waiting = currentWishes.filter(w => !w.fulfilled).length;
    stars = 180 + pubCount * 12;
    document.getElementById('seaStat').textContent = '星愿海 · 公开 ' + pubCount + ' 条 · 等光 ' + waiting + ' 条';
    renderWishes();
  } catch {}
}
refresh();

(async function(){
  try {
    const r = await fetch('/api/wall-pulse');
    const j = await r.json();
    document.getElementById('wait').textContent = j.line;
  } catch {
    document.getElementById('wait').textContent = '还在等的愿：未接入';
  }
})();

const drawer = document.getElementById('drawer');
document.getElementById('btnToggleDrawer').onclick = () => {
  const open = drawer.classList.toggle('open');
  document.getElementById('btnToggleDrawer').textContent = open ? '收起心愿面板' : '查看心愿与互助';
  if (open) refresh();
};
document.getElementById('btnRefresh').onclick = refresh;

document.getElementById('tabWishes').onclick = () => {
  document.getElementById('tabWishes').classList.add('active');
  document.getElementById('tabOffer').classList.remove('active');
  document.getElementById('panelWishes').style.display = 'flex';
  document.getElementById('panelOffer').style.display = 'none';
};
document.getElementById('tabOffer').onclick = () => {
  document.getElementById('tabOffer').classList.add('active');
  document.getElementById('tabWishes').classList.remove('active');
  document.getElementById('panelWishes').style.display = 'none';
  document.getElementById('panelOffer').style.display = 'flex';
};

document.getElementById('panelWishes').onclick = async (e) => {
  const btn = e.target.closest('[data-act]');
  if (!btn) return;
  const act = btn.dataset.act, id = btn.dataset.id, note = document.getElementById('note');
  if (act === 'withdraw') {
    const r = await fetch('/api/withdraw', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({id})});
    if (r.ok) {
      note.textContent = '心愿已安全撤回。';
      await refresh();
    } else {
      note.textContent = (await r.text()).trim() || '撤回失败，请稍后再试。';
    }
  } else if (act === 'match') {
    const r = await fetch('/api/match?id=' + encodeURIComponent(id));
    if (r.ok) {
      const j = await r.json();
      const helpers = Array.isArray(j.helpers) ? j.helpers : [];
      if (helpers.length) {
        const inp = document.querySelector('[data-helper-for="' + CSS.escape(id) + '"]');
        if (inp) inp.value = helpers[0].helper_id || '';
        note.textContent = '找到 ' + helpers.length + ' 位可匹配帮助者，已填入首位代号。';
      } else {
        note.textContent = '暂时还没有同标签的帮助登记，可去「登记我的能力」添加。';
      }
    }
  } else if (act === 'confirm') {
    const inp = document.querySelector('[data-helper-for="' + CSS.escape(id) + '"]');
    const helper_id = inp ? inp.value.trim() : '';
    if (!helper_id) { note.textContent = '请先填写回应者代号再确认。'; return; }
    const r = await fetch('/api/confirm', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({id, helper_id})});
    if (r.ok) {
      note.textContent = '已由持本机令牌者记录确认（代号由填写者自填，未经身份核验）。';
      await refresh();
    } else {
      note.textContent = (await r.text()).trim() || '确认失败，请检查代号。';
    }
  }
};

document.getElementById('panelOffer').onsubmit = async (e) => {
  e.preventDefault();
  const helper_id = document.getElementById('offerHelper').value.trim();
  const tag = document.getElementById('offerTag').value.trim() || 'healing/wish';
  const capacity = parseInt(document.getElementById('offerCap').value, 10) || 1;
  const out = document.getElementById('offerNote');
  if (!helper_id) { out.textContent = '请填写你的称呼或代号。'; return; }
  const r = await fetch('/api/offer', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({helper_id, tag, capacity})});
  if (r.ok) {
    document.getElementById('offerHelper').value = '';
    out.textContent = '已登记真实帮助意愿（标签：' + tag + '，可承接 ' + capacity + ' 次）。';
  } else {
    out.textContent = (await r.text()).trim() || '登记失败，请稍后再试。';
  }
};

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
    document.getElementById('visHint').textContent = pub
      ? '当前：放进本机星愿海，可供持本机令牌者查看与互助'
      // 候选措辞（待 Zack 定稿）
      : '当前：私密愿不进入星愿海，只会通过 POST 交给运行 heal 的这个程序保存；若开了 --lan，该程序可能在另一台机器上且为明文传输';
  });
});

document.getElementById('f').onsubmit = async (e) => {
  e.preventDefault();
  const inp = txtEl, note = document.getElementById('note'), btn = document.getElementById('btnWishSubmit'), text = inp.value.trim();
  if (!text) return;
  const pub = document.querySelector('input[name="vis"]:checked').value === 'pub';
  btn.disabled = true;
  btn.textContent = '寄出中…';
  try {
    const r = await fetch('/api/wish', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({text, public:pub})});
    if (r.ok) {
      inp.value = '';
      syncCharCnt();
      note.textContent = pub ? '心愿已轻轻放进星愿海。' : '已加密留在你本机，只有你自己能读。';
      await refresh();
    } else {
      note.textContent = (await r.text()).trim() || '未能收下，请稍后再试。';
    }
  } catch {
    note.textContent = '连接中断，刚才的心愿还没寄出，请再点一次。';
  } finally {
    btn.disabled = false;
    btn.textContent = '许愿';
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
  el.textContent = isToday
    ? '138 亿年星尘演化 → 你来到地球的第 ' + days + ' 天 · 生日快乐，愿今天你也被温柔接住'
    : '138 亿年星尘演化 → 你来到地球的第 ' + days + ' 天（仅存本机）';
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
    b.textContent = '432Hz 轻音：开';
  } else {
    audioCtx.close(); audioCtx = null;
    b.textContent = '432Hz 轻音：关';
  }
};
</script>
</body>
</html>`
