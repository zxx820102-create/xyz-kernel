package main

const healingPortalHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ · 一颗种子 · 星愿海</title>
<style>
  html,body{margin:0;height:100%;background:#04060d;color:#eef2ff;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;overflow:hidden}
  canvas{position:fixed;inset:0;width:100%;height:100%}
  .dock{position:fixed;left:50%;bottom:28px;transform:translateX(-50%);width:min(480px,92vw);display:flex;flex-direction:column;gap:10px;z-index:2}
  .row{display:flex;gap:8px;background:rgba(12,17,30,.72);backdrop-filter:blur(16px);border:1px solid rgba(255,255,255,.12);border-radius:999px;padding:6px 8px 6px 16px}
  input{flex:1;background:transparent;border:none;color:#f8fafc;font-size:14px;outline:none}
  button{background:linear-gradient(135deg,#fbbf24,#f59e0b);color:#111827;border:none;border-radius:999px;padding:8px 16px;font-weight:600;cursor:pointer;font-size:13px}
  .opts{display:flex;justify-content:center;gap:16px;font-size:12px;color:#94a3b8}
  .opts label{cursor:pointer;display:flex;align-items:center;gap:5px}
  .wait{text-align:center;font-size:12px;color:#94a3b8;letter-spacing:.04em}
  .sound{background:transparent;color:#94a3b8;border:1px solid rgba(255,255,255,.14);padding:3px 10px;font-size:11px;font-weight:400}
</style>
</head>
<body>
<canvas id="c"></canvas>
<div class="dock">
  <form class="row" id="f">
    <input id="txt" placeholder="写下一个心愿，化作一粒光…" maxlength="200" autocomplete="off" />
    <button type="submit">许愿</button>
  </form>
  <div class="wait" id="wait">还在等的愿：…</div>
  <div class="opts">
    <label><input type="radio" name="vis" value="pub" checked /> 放进星愿海</label>
    <label><input type="radio" name="vis" value="priv" /> 只给自己（加密存盘）</label>
    <button class="sound" id="snd" type="button">432Hz 轻音：关</button>
  </div>
</div>
<script>
const c = document.getElementById('c'), ctx = c.getContext('2d');
let W, H, stars = 180;
function resize(){ W = c.width = innerWidth*devicePixelRatio; H = c.height = innerHeight*devicePixelRatio; }
addEventListener('resize', resize); resize();

const GOLDEN_ANGLE = 137.508 * Math.PI / 180;
const CYCLE = 16.18; // 6.18s small breath + 10.0s deep breath (golden ratio)
function breathScale(t){
  const p = t % CYCLE;
  if (p < 2.36) return 0.92 + 0.08 * (p/2.36);
  if (p < 6.18) return 1.00 - 0.08 * ((p-2.36)/3.82);
  if (p < 10.0) return 0.92 + 0.14 * ((p-6.18)/3.82);
  return 1.06 - 0.14 * ((p-10.0)/6.18);
}

function draw(ms){
  const t = ms / 1000, sc = breathScale(t);
  ctx.fillStyle = 'rgba(4,6,13,0.22)';
  ctx.fillRect(0,0,W,H);
  const cx = W/2, cy = H*0.44, step = Math.min(W,H)*0.022*sc;
  for (let n=1; n<=stars; n++){
    const a = n * GOLDEN_ANGLE + t*0.03;
    const r = Math.sqrt(n) * step;
    const x = cx + Math.cos(a)*r, y = cy + Math.sin(a)*r;
    const hue = 38 + (n%45)*0.6;
    const sz = (1.6 + (n%5)*0.45) * devicePixelRatio * sc;
    ctx.beginPath();
    ctx.fillStyle = 'hsla('+hue+',90%,72%,'+(0.35 + 0.45*Math.sin(t*0.6 + n*0.15))+')';
    ctx.arc(x,y,sz,0,Math.PI*2);
    ctx.fill();
  }
  requestAnimationFrame(draw);
}
requestAnimationFrame(draw);

async function refresh(){
  try {
    const r = await fetch('/api/wishes');
    const j = await r.json();
    stars = 180 + (j.public_count||0)*12;
  } catch {}
}
refresh();
(async function(){ try { const r = await fetch('/api/wall-pulse'); const j = await r.json(); document.getElementById('wait').textContent = j.line; } catch { document.getElementById('wait').textContent = '还在等的愿：未接入'; } })();

document.getElementById('f').onsubmit = async (e) => {
  e.preventDefault();
  const inp = document.getElementById('txt'), text = inp.value.trim();
  if (!text) return;
  const pub = document.querySelector('input[name="vis"]:checked').value === 'pub';
  const r = await fetch('/api/wish', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({text, public:pub})});
  if (r.ok) { inp.value = ''; stars += 12; }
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
