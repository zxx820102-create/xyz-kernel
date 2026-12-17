package main

import "net/http"

// warmSanctuaryHTML is a parallel minimalist single-screen sanctuary view (/sanctuary) backed by
// the exact same P2PCareNode + kernel/healing API as the full Warm PWA (/), enabling calm
// everyday use and blinded A/B usability trials via `xyz-hyper trial`.
const warmSanctuaryHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ 极简许愿静室</title>
<style>
  body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC",sans-serif; background:#faf7f2; color:#2b2623; display:grid; place-items:center; min-height:100vh; padding:20px; }
  main { width:min(560px,100%); background:#fffdf9; border:1px solid #eadfd2; border-radius:20px; padding:28px; box-shadow:0 12px 40px rgba(80,60,40,.06); }
  h1 { margin:0 0 6px; font-size:22px; font-weight:600; }
  p.sub { margin:0 0 18px; color:#6d6259; font-size:14px; line-height:1.6; }
  textarea { width:100%; box-sizing:border-box; min-height:88px; border:1px solid #dfd3c4; border-radius:12px; padding:12px; font-size:15px; background:#fff; color:#2b2623; resize:vertical; }
  .row { display:flex; gap:10px; margin-top:12px; flex-wrap:wrap; }
  button, a.btn { cursor:pointer; border:none; border-radius:999px; padding:10px 18px; font-size:14px; font-weight:500; text-decoration:none; }
  button.primary { background:#c96b4b; color:#fff; }
  a.btn { background:#f1e8dc; color:#3d352f; }
  ul { list-style:none; padding:0; margin:22px 0 0; display:grid; gap:10px; }
  li { background:#faf5ee; border-radius:12px; padding:12px 14px; font-size:14px; line-height:1.5; }
  .meta { font-size:12px; color:#85776b; margin-top:4px; }
</style>
</head>
<body>
<main>
  <h1>留下一颗真实的心愿</h1>
  <p class="sub">这里没有广告、没有算法、没有抽成。写下此刻最需要的一点光，或者给陌生人留下一句回应。</p>
  <textarea id="wish" placeholder="此刻最希望被看见的一件小事…"></textarea>
  <div class="row">
    <button class="primary" onclick="postWish()">放进星愿海</button>
    <a class="btn" href="/api/export.xyz">带走我的 .xyz 存档</a>
    <a class="btn" href="/">切回完整版</a>
  </div>
  <ul id="list"></ul>
</main>
<script>
async function refresh() {
  const r = await fetch('/api/state');
  if (!r.ok) return;
  const d = await r.json();
  const ul = document.getElementById('list');
  ul.innerHTML = '';
  for (const w of (d.wishes || []).slice(0, 12)) {
    const li = document.createElement('li');
    li.textContent = w.text || '';
    const m = document.createElement('div');
    m.className = 'meta';
    m.textContent = (w.author_name || '旅人') + ' · ' + (w.status || 'open');
    li.appendChild(m);
    ul.appendChild(li);
  }
}
async function postWish() {
  const el = document.getElementById('wish');
  const text = el.value.trim();
  if (!text) return;
  const r = await fetch('/api/wish', { method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({text, author:'我'}) });
  if (!r.ok) { alert(await r.text()); return; }
  const w = await r.json(), token = r.headers.get('X-Warm-Self');
  if (token && w && w.id) {
    try { localStorage.setItem('warm-owner:' + w.id, token); }
    catch { alert('愿已写下。浏览器存储不可用，之后可能无法在本页确认收到帮助。'); }
  }
  el.value = '';
  refresh();
}
refresh();
</script>
</body>
</html>`

func handleWarmSanctuary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(warmSanctuaryHTML))
}
