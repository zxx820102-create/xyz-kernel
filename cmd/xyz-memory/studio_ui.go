package main

const studioHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ 主权记忆室 · 本地加密</title>
<style>
  :root { --bg:#faf7f2; --card:#fffdf9; --line:#e8dfd3; --ink:#2a2521; --muted:#786d63; --accent:#b85d3b; --soft:#f3ebe0; }
  * { box-sizing:border-box; }
  body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",sans-serif; background:var(--bg); color:var(--ink); line-height:1.6; }
  .wrap { max-width:860px; margin:0 auto; padding:28px 18px 96px; }
  header { display:flex; justify-content:space-between; align-items:flex-end; gap:12px; flex-wrap:wrap; margin-bottom:20px; }
  h1 { margin:0; font-size:22px; font-weight:600; }
  .sub { font-size:13px; color:var(--muted); margin-top:4px; }
  .pill { background:var(--soft); color:var(--ink); padding:6px 12px; border-radius:999px; font-size:12px; font-weight:500; }
  .card { background:var(--card); border:1px solid var(--line); border-radius:18px; padding:18px; margin-bottom:16px; box-shadow:0 8px 28px rgba(60,45,30,.04); }
  .drop { border:1.5px dashed #d6c8b6; border-radius:14px; padding:16px; text-align:center; cursor:pointer; background:#fcf9f4; transition:.15s; }
  .drop.over { border-color:var(--accent); background:#fdf1ea; }
  .row { display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-top:10px; }
  select, input[type=text], textarea { font:inherit; color:var(--ink); background:#fff; border:1px solid var(--line); border-radius:10px; padding:8px 12px; }
  input[type=text] { flex:1; min-width:200px; }
  textarea { width:100%; min-height:68px; margin-top:10px; resize:vertical; }
  button { cursor:pointer; border:none; border-radius:999px; padding:8px 16px; font:inherit; font-size:13px; font-weight:500; }
  button.primary { background:var(--accent); color:#fff; }
  button.soft { background:var(--soft); color:var(--ink); }
  button.soft.active { background:var(--ink); color:#fff; }
  .list { display:grid; gap:10px; margin-top:12px; }
  .item { display:flex; gap:10px; align-items:flex-start; background:#fcfaf6; border:1px solid var(--line); border-radius:12px; padding:12px; }
  .item-body { flex:1; min-width:0; }
  .meta { font-size:12px; color:var(--muted); display:flex; gap:8px; flex-wrap:wrap; margin-bottom:4px; }
  .badge { background:var(--soft); padding:1px 8px; border-radius:999px; color:var(--ink); }
  .text { white-space:pre-wrap; word-break:break-word; font-size:14px; }
  .bar { position:fixed; left:50%; bottom:18px; transform:translateX(-50%); background:var(--ink); color:#fff; padding:10px 16px; border-radius:999px; display:none; align-items:center; gap:12px; box-shadow:0 12px 32px rgba(0,0,0,.22); z-index:10; }
  .bar.show { display:flex; }
  .msg { font-size:13px; color:var(--accent); margin-top:8px; min-height:20px; }
  .tip { display:flex; justify-content:space-between; align-items:center; gap:10px; background:#fdf4e7; border:1px solid #ead4b7; border-radius:12px; padding:10px 14px; margin-bottom:14px; font-size:13px; color:#5e3f24; }
  .tip code { background:rgba(184,93,59,.1); padding:1px 6px; border-radius:6px; font-size:12px; }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div>
      <h1>XYZ 主权记忆室</h1>
      <div class="sub">仅本机 127.0.0.1 运行 · 本地 AES-256-GCM 自动多卷加密 · 原件永不上传</div>
    </div>
    <div class="pill" id="stats">加载中…</div>
  </header>

  <div class="tip" id="keyTip">
    <span>防丢提醒：首次使用请尽快在终端运行 <code>xyz-memory key-split</code> 备份 2-of-3 恢复份额（丢钥匙将无法解密）。分卷已采用无冲突命名，可直接放进网盘/Syncthing 跨设备同步。</span>
    <button class="soft" id="dismissTip">知道了</button>
  </div>

  <section class="card">
    <div class="drop" id="drop">拖入 ChatGPT / Claude 的 conversations.json、.jsonl、.md 或 .txt 文件，或点击选择（自动去重、按卷加密）</div>
    <input type="file" id="file" hidden />
    <textarea id="note" placeholder="也可以直接在这里记下一段想法、决定或从任意 AI 复制过来的段落…"></textarea>
    <div class="row">
      <select id="src">
        <option value="text">笔记 / 摘录</option>
        <option value="chatgpt">ChatGPT</option>
        <option value="claude">Claude</option>
        <option value="deepseek">DeepSeek</option>
        <option value="kimi">Kimi</option>
        <option value="qwen">通义千问 Qwen</option>
        <option value="doubao">豆包 Doubao</option>
        <option value="glm">智谱 GLM</option>
        <option value="gemini">Gemini</option>
        <option value="grok">Grok</option>
        <option value="muse">Muse</option>
        <option value="codex">Codex</option>
        <option value="claude-code">Claude Code</option>
      </select>
      <button class="primary" id="saveBtn">加密收入本地记忆库</button>
    </div>
    <div class="msg" id="msg"></div>
  </section>

  <section class="card" id="cosmosCard" style="display:none">
    <div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:8px">
      <strong>因果卡带尺（公开只读 · .xyz 已验真）</strong>
      <span class="pill" id="cosmosMeta"></span>
    </div>
    <div class="row" style="margin-top:0">
      <select id="cosmosCart" style="display:none"></select>
      <input type="text" id="cosmosTarget" placeholder="输入任意节点名或 ID（如 人类神经元 / 核合成），离线追溯完整因果链…" />
      <button class="primary" id="cosmosBtn">追溯因果链</button>
    </div>
    <div class="list" id="cosmosOut"></div>
  </section>

  <section class="card">
    <div class="row" style="margin-top:0">
      <input type="text" id="q" placeholder="跨所有加密卷即时搜索关键词…" />
      <button class="primary" id="searchBtn">搜索</button>
    </div>
    <div class="row" id="filters"></div>
    <div class="list" id="list"></div>
  </section>
</div>

<div class="bar" id="bar">
  <span id="selCount">已选 0 条</span>
  <button class="primary" id="copyBtn">复制安全交接摘录</button>
  <button class="soft" id="wisdomBtn">提炼脱敏经验胶囊</button>
  <button class="soft" id="failedBtn">提炼避坑反例胶囊</button>
  <button class="soft" id="clearBtn">清空</button>
</div>

<script>
let activeSrc = '', selected = new Set();
const $ = id => document.getElementById(id);

async function doSearch() {
  const r = await fetch('/api/search?q=' + encodeURIComponent($('q').value) + '&source=' + encodeURIComponent(activeSrc));
  if (!r.ok) return;
  const d = await r.json();
  $('stats').textContent = d.volumes + ' 卷 · ' + d.total + ' 条加密记忆';
  const f = $('filters'); f.replaceChildren();
  const sources = [['', '全部 (' + d.total + ')']];
  for (const [k, v] of Object.entries(d.by_source || {})) sources.push([k, k + ' (' + v + ')']);
  sources.forEach(([k, label]) => {
    const b = document.createElement('button');
    b.className = 'soft' + (activeSrc === k ? ' active' : '');
    b.textContent = label;
    b.onclick = () => { activeSrc = k; doSearch(); };
    f.appendChild(b);
  });
  const l = $('list'); l.replaceChildren();
  if (!d.matches || d.matches.length === 0) {
    const empty = document.createElement('div'); empty.className = 'sub'; empty.textContent = '暂无匹配记录。'; l.appendChild(empty); return;
  }
  d.matches.forEach(m => {
    const el = document.createElement('div'); el.className = 'item';
    const cb = document.createElement('input'); cb.type = 'checkbox'; cb.checked = selected.has(m.id);
    cb.onchange = () => { if (cb.checked) selected.add(m.id); else selected.delete(m.id); updateBar(); };
    const body = document.createElement('div'); body.className = 'item-body';
    const meta = document.createElement('div'); meta.className = 'meta';
    const s = document.createElement('span'); s.className = 'badge'; s.textContent = m.source;
    const role = document.createElement('span'); role.textContent = m.role + ' · ' + m.volume;
    meta.append(s, role);
    const txt = document.createElement('div'); txt.className = 'text'; txt.textContent = m.text;
    body.append(meta, txt); el.append(cb, body); l.appendChild(el);
  });
}

function updateBar() {
  $('selCount').textContent = '已勾选 ' + selected.size + ' 条';
  $('bar').classList.toggle('show', selected.size > 0);
}

async function importPayload(filename, content) {
  const r = await fetch('/api/import', {
    method: 'POST', headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({source: $('src').value, filename, content})
  });
  if (!r.ok) { $('msg').textContent = '导入失败：' + await r.text(); return; }
  const j = await r.json();
  $('msg').textContent = '已加密收入 ' + j.added + ' 条（跳过重复 ' + j.skipped_dup + ' 条，新写 ' + j.volumes_written + ' 卷）';
  $('note').value = '';
  doSearch();
}

$('saveBtn').onclick = () => { if ($('note').value.trim()) importPayload('note.md', $('note').value); };
$('searchBtn').onclick = doSearch;
$('q').onkeydown = e => { if (e.key === 'Enter') doSearch(); };
$('drop').onclick = () => $('file').click();
$('drop').ondragover = e => { e.preventDefault(); $('drop').classList.add('over'); };
$('drop').ondragleave = () => $('drop').classList.remove('over');
$('drop').ondrop = async e => {
  e.preventDefault(); $('drop').classList.remove('over');
  const f = e.dataTransfer.files[0]; if (f) importPayload(f.name, await f.text());
};
$('file').onchange = async e => { const f = e.target.files[0]; if (f) importPayload(f.name, await f.text()); };
$('clearBtn').onclick = () => { selected.clear(); updateBar(); doSearch(); };
$('copyBtn').onclick = async () => {
  const r = await fetch('/api/excerpt', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [...selected]}) });
  if (!r.ok) { $('msg').textContent = '生成摘录失败'; return; }
  const text = await r.text();
  try { await navigator.clipboard.writeText(text); $('msg').textContent = '已复制安全交接摘录到剪贴板，可直接发给新窗口或新 AI'; }
  catch { $('msg').textContent = text; }
};
$('wisdomBtn').onclick = async () => {
  const r = await fetch('/api/wisdom-capsule', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [...selected]}) });
  if (!r.ok) { $('msg').textContent = '提炼经验胶囊失败'; return; }
  const text = await r.text();
  try { await navigator.clipboard.writeText(text); $('msg').textContent = '已复制脱敏经验胶囊（已自动遮蔽邮箱/路径/手机号），可安全反哺中/大 XYZ'; }
  catch { $('msg').textContent = text; }
};
$('failedBtn').onclick = async () => {
  const r = await fetch('/api/failed-lesson', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [...selected]}) });
  if (!r.ok) { $('msg').textContent = '提炼避坑胶囊失败'; return; }
  const text = await r.text();
  try { await navigator.clipboard.writeText(text); $('msg').textContent = '已复制脱敏负知识避坑胶囊（带证伪模板），可汇入中/大 XYZ 防止重复踩坑'; }
  catch { $('msg').textContent = text; }
};
$('dismissTip').onclick = () => { $('keyTip').style.display = 'none'; try { localStorage.setItem('xyz_key_tip_seen', '1'); } catch {} };
try { if (localStorage.getItem('xyz_key_tip_seen') === '1') $('keyTip').style.display = 'none'; } catch {}
async function initCosmos() {
  const r = await fetch('/api/cosmos/status');
  if (!r.ok) return;
  const d = await r.json();
  if (!d.attached) return;
  $('cosmosCard').style.display = 'block';
  const carts = d.cartridges || [];
  if (carts.length > 1) {
    const sel = $('cosmosCart'); sel.replaceChildren();
    const allOpt = document.createElement('option'); allOpt.value = ''; allOpt.textContent = '全部卡带 (' + carts.length + ' · 自动匹配)'; sel.appendChild(allOpt);
    carts.forEach(c => { const o = document.createElement('option'); o.value = c.name; o.textContent = c.name + ' (' + c.nodes + ' 节点)'; sel.appendChild(o); });
    sel.style.display = 'inline-block';
  }
  $('cosmosMeta').textContent = (carts.length > 1 ? carts.length + ' 张卡带 · ' : '') + 'B 图可达 ' + (d.b_reach && d.b_reach.Pct || '') + ' · ' + d.nodes + ' 节点 / ' + d.edges + ' 边 · Merkle ' + String(d.root_merkle_hex || '').slice(0, 12);
}
async function traceCosmos() {
  const q = $('cosmosTarget').value.trim(); if (!q) return;
  const out = $('cosmosOut'); out.replaceChildren();
  const cart = $('cosmosCart').value || '';
  const r = await fetch('/api/cosmos/path?mode=B&target=' + encodeURIComponent(q) + (cart ? '&capsule=' + encodeURIComponent(cart) : ''));
  if (!r.ok) { const e = document.createElement('div'); e.className = 'sub'; e.textContent = '未找到或校验失败：' + await r.text(); out.appendChild(e); return; }
  const p = await r.json();
  const hitCart = r.headers.get('X-XYZ-Cartridge') || '';
  const hdr = document.createElement('div'); hdr.className = 'sub';
  hdr.textContent = (hitCart ? '[' + hitCart + '.xyz] ' : '') + '状态：' + p.Status + ' · 共 ' + (p.Steps ? p.Steps.length : 0) + ' 步' + (p.ViaPending ? '（含待核边）' : '');
  out.appendChild(hdr);
  (p.Steps || []).forEach((s, i) => {
    const el = document.createElement('div'); el.className = 'item';
    const body = document.createElement('div'); body.className = 'item-body';
    const meta = document.createElement('div'); meta.className = 'meta';
    meta.textContent = '#' + (i + 1) + ' · ' + (s.Layer || '') + ' · ' + (s.Grade || '') + ' · ' + (s.Relation || '');
    const txt = document.createElement('div'); txt.className = 'text';
    txt.textContent = s.From + ' → ' + s.To + (s.How ? '（' + s.How + '）' : '');
    body.append(meta, txt); el.appendChild(body); out.appendChild(el);
  });
}
$('cosmosBtn').onclick = traceCosmos;
$('cosmosTarget').onkeydown = e => { if (e.key === 'Enter') traceCosmos(); };
doSearch();
initCosmos();
</script>
</body>
</html>`
