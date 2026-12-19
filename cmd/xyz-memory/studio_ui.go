package main

const studioHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ Sovereign Memory Studio · Local Encrypted</title>
<style>
  :root { --bg:#faf7f2; --card:#fffdf9; --line:#e8dfd3; --ink:#2a2521; --muted:#786d63; --accent:#b85d3b; --soft:#f3ebe0; }
  * { box-sizing:border-box; }
  body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",sans-serif; background:var(--bg); color:var(--ink); line-height:1.6; }
  .wrap { max-width:860px; margin:0 auto; padding:28px 18px 96px; }
  header { display:flex; justify-content:space-between; align-items:flex-end; gap:12px; flex-wrap:wrap; margin-bottom:20px; }
  h1 { margin:0; font-size:22px; font-weight:600; }
  .sub { font-size:13px; color:var(--muted); margin-top:4px; }
  .hdr-right { display:flex; gap:8px; align-items:center; flex-wrap:wrap; }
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
  .bar { position:fixed; left:50%; bottom:18px; transform:translateX(-50%); background:var(--ink); color:#fff; padding:10px 16px; border-radius:999px; display:none; align-items:center; gap:10px; flex-wrap:wrap; justify-content:center; box-shadow:0 12px 32px rgba(0,0,0,.22); z-index:10; max-width:94vw; }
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
      <h1 id="tTitle">XYZ 主权记忆室</h1>
      <div class="sub" id="tSub">仅本机 127.0.0.1 运行 · 本地 AES-256-GCM 自动多卷加密 · 原件永不上传</div>
    </div>
    <div class="hdr-right">
      <div class="pill" id="stats">…</div>
      <button class="soft" id="langBtn">EN / 中文</button>
    </div>
  </header>

  <div class="tip" id="keyTip">
    <span id="tKeyTip">防丢提醒：可点击右侧免终端生成 2-of-3 离线恢复份额并现场演练验证（丢钥匙将无法解密）。分卷已采用无冲突命名，可直接放进网盘/Syncthing 跨设备同步。</span>
    <div class="hdr-right">
      <button class="primary" id="keyWizBtn">2-of-3 备份向导</button>
      <button class="soft" id="dismissTip">知道了</button>
    </div>
  </div>
  <section class="card" id="keyWizCard" style="display:none">
    <div class="row" style="margin-top:0;justify-content:space-between">
      <strong id="tKeyWiz">2-of-3 离线防丢份额与恢复演练（仅本机内存，永不入网）</strong>
      <button class="primary" id="genSharesBtn">生成 3 份恢复份额</button>
    </div>
    <div class="list" id="sharesOut"></div>
    <div class="row">
      <input type="text" id="shA" placeholder="份额 A (如 1-...)" />
      <input type="text" id="shB" placeholder="份额 B (如 2-...)" />
      <button class="soft" id="verifySharesBtn">验证能否恢复钥匙</button>
    </div>
    <div class="msg" id="keyWizMsg"></div>
  </section>

  <section class="card">
    <div class="drop" id="drop">拖入 ChatGPT / Claude 的 conversations.json、.jsonl、.md 或 .txt 文件，或点击选择（自动去重、按卷加密）</div>
    <input type="file" id="file" hidden />
    <textarea id="note" placeholder="也可以直接在这里记下一段想法、决定或从任意 AI 复制过来的段落…"></textarea>
    <div class="row">
      <select id="src">
        <option value="text">Notes / 笔记摘录</option>
        <option value="chatgpt">ChatGPT</option>
        <option value="claude">Claude</option>
        <option value="deepseek">DeepSeek</option>
        <option value="kimi">Kimi</option>
        <option value="qwen">Qwen / 通义千问</option>
        <option value="doubao">Doubao / 豆包</option>
        <option value="glm">GLM / 智谱</option>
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

  <section class="card" id="cosmosCard">
    <div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:8px">
      <strong id="tCosmosTitle">因果卡带尺（公开只读 · .xyz 已验真）</strong>
      <div class="hdr-right">
        <span class="pill" id="cosmosMeta"></span>
        <button class="soft" id="forgeToggleBtn">铸造 .xyz 卡带</button>
        <button class="soft" id="installCartBtn">安装 .xyz 卡带</button>
        <input type="file" id="cartFile" accept=".xyz" hidden />
      </div>
    </div>
    <div id="forgeBox" style="display:none;margin-bottom:10px;padding:12px;border:1px solid var(--line);border-radius:12px;background:#fcfaf6">
      <div class="row" style="margin-top:0">
        <input type="text" id="forgeName" placeholder="卡带名（如 physics / clinic / family）" />
        <button class="primary" id="forgeMountBtn">铸造并挂载</button>
        <button class="soft" id="forgeDlBtn">铸造并导出 .xyz</button>
      </div>
      <textarea id="forgeText" placeholder="每行一条因果：起点 -> 终点 | 机制说明 | 来源（或直接粘贴 16 列标准 TSV）"></textarea>
    </div>
    <div class="row" id="cosmosQueryRow" style="margin-top:0;display:none">
      <select id="cosmosCart" style="display:none"></select>
      <input type="text" id="cosmosTarget" placeholder="输入任意节点名或 ID（如 人类神经元 / 核合成），离线追溯完整因果链…" />
      <button class="primary" id="cosmosBtn">追溯因果链</button>
    </div>
    <div class="msg" id="cosmosMsg"></div>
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
const I18N = {
  zh: {
    title: 'XYZ 主权记忆室',
    sub: '仅本机 127.0.0.1 运行 · 本地 AES-256-GCM 自动多卷加密 · 原件永不上传',
    tip: '防丢提醒：首次使用请尽快在终端运行 <code>xyz-memory key-split</code> 备份 2-of-3 恢复份额（丢钥匙将无法解密）。分卷已采用无冲突命名，可直接放进网盘/Syncthing 跨设备同步。',
    dismiss: '知道了',
    drop: '拖入 ChatGPT / Claude 的 conversations.json、.jsonl、.md 或 .txt 文件，或点击选择（自动去重、按卷加密）',
    notePh: '也可以直接在这里记下一段想法、决定或从任意 AI 复制过来的段落…',
    save: '加密收入本地记忆库',
    cosmosTitle: '因果卡带尺（公开只读 · .xyz 已验真）',
    cosmosNone: '尚未挂载因果卡带（点右侧即可一键验签安装）',
    installCart: '安装 .xyz 卡带',
    cosmosPh: '输入任意节点名或 ID，离线追溯完整因果链…',
    trace: '追溯因果链',
    searchPh: '跨所有加密卷即时搜索关键词…',
    search: '搜索',
    all: '全部',
    empty: '暂无匹配记录。',
    copy: '复制安全交接摘录',
    wisdom: '提炼脱敏经验胶囊',
    failed: '提炼避坑反例胶囊',
    clear: '清空',
    allCarts: n => '全部卡带 (' + n + ' · 自动匹配)',
    stats: (v, t) => v + ' 卷 · ' + t + ' 条加密记忆',
    sel: n => '已勾选 ' + n + ' 条',
    cartOk: d => '验签通过并已热插拔卡带：' + d.name + '.xyz（' + d.nodes + ' 节点 / ' + d.edges + ' 边，Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + '）'
  },
  en: {
    title: 'XYZ Sovereign Memory Studio',
    sub: 'Loopback 127.0.0.1 only · Local AES-256-GCM encrypted volumes · Originals never leave your device',
    tip: 'Backup reminder: run <code>xyz-memory key-split</code> in your terminal for 2-of-3 offline recovery shares. Immutable volume names sync conflict-free via iCloud / Dropbox / Syncthing.',
    dismiss: 'Got it',
    drop: 'Drop ChatGPT / Claude conversations.json, .jsonl, .md, or .txt here, or click to pick (deduplicated & encrypted)',
    notePh: 'Or paste a thought, decision, or excerpt from any AI here…',
    save: 'Encrypt into Local Vault',
    cosmosTitle: 'Causal Cartridge Ruler (Public Read-Only · .xyz Verified)',
    cosmosNone: 'No cartridge mounted yet (click Install to verify & hot-plug)',
    installCart: 'Install .xyz Cartridge',
    cosmosPh: 'Enter any node name or ID to trace its verified causal chain offline…',
    trace: 'Trace Chain',
    searchPh: 'Search across all encrypted volumes…',
    search: 'Search',
    all: 'All',
    empty: 'No matching records.',
    copy: 'Copy Safe Handoff',
    wisdom: 'Distill Wisdom Capsule',
    failed: 'Distill FailedLesson',
    clear: 'Clear',
    allCarts: n => 'All Cartridges (' + n + ' · Auto)',
    stats: (v, t) => v + ' vols · ' + t + ' encrypted memories',
    sel: n => n + ' selected',
    cartOk: d => 'Verified & hot-plugged ' + d.name + '.xyz (' + d.nodes + ' nodes / ' + d.edges + ' edges, Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + ')'
  }
};
let lang = (function() {
  try { const s = localStorage.getItem('xyz_lang'); if (s === 'zh' || s === 'en') return s; } catch {}
  return (navigator.language || 'zh').toLowerCase().startsWith('zh') ? 'zh' : 'en';
})();
let activeSrc = '', selected = new Set();
const $ = id => document.getElementById(id);
const T = () => I18N[lang];

function applyLang() {
  const t = T();
  document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
  $('tTitle').textContent = t.title;
  $('tSub').textContent = t.sub;
  $('tKeyTip').innerHTML = t.tip;
  $('dismissTip').textContent = t.dismiss;
  $('drop').textContent = t.drop;
  $('note').placeholder = t.notePh;
  $('saveBtn').textContent = t.save;
  $('tCosmosTitle').textContent = t.cosmosTitle;
  $('installCartBtn').textContent = t.installCart;
  $('cosmosTarget').placeholder = t.cosmosPh;
  $('cosmosBtn').textContent = t.trace;
  $('q').placeholder = t.searchPh;
  $('searchBtn').textContent = t.search;
  $('copyBtn').textContent = t.copy;
  $('wisdomBtn').textContent = t.wisdom;
  $('failedBtn').textContent = t.failed;
  $('clearBtn').textContent = t.clear;
  updateBar();
}

async function doSearch() {
  const r = await fetch('/api/search?q=' + encodeURIComponent($('q').value) + '&source=' + encodeURIComponent(activeSrc));
  if (!r.ok) return;
  const d = await r.json();
  $('stats').textContent = T().stats(d.volumes, d.total);
  const f = $('filters'); f.replaceChildren();
  const sources = [['', T().all + ' (' + d.total + ')']];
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
    const empty = document.createElement('div'); empty.className = 'sub'; empty.textContent = T().empty; l.appendChild(empty); return;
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
  $('selCount').textContent = T().sel(selected.size);
  $('bar').classList.toggle('show', selected.size > 0);
}

async function importPayload(filename, content) {
  const r = await fetch('/api/import', {
    method: 'POST', headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({source: $('src').value, filename, content})
  });
  if (!r.ok) { $('msg').textContent = (lang === 'zh' ? '导入失败：' : 'Import failed: ') + await r.text(); return; }
  const j = await r.json();
  $('msg').textContent = lang === 'zh'
    ? '已加密收入 ' + j.added + ' 条（跳过重复 ' + j.skipped_dup + ' 条，新写 ' + j.volumes_written + ' 卷）'
    : 'Encrypted ' + j.added + ' records (' + j.skipped_dup + ' dup skipped, ' + j.volumes_written + ' vol written)';
  $('note').value = '';
  doSearch();
}

async function copyEndpoint(url, okZh, okEn) {
  const r = await fetch(url, { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [...selected]}) });
  if (!r.ok) { $('msg').textContent = (lang === 'zh' ? '操作失败：' : 'Failed: ') + await r.text(); return; }
  const text = await r.text();
  try { await navigator.clipboard.writeText(text); $('msg').textContent = lang === 'zh' ? okZh : okEn; }
  catch { $('msg').textContent = text; }
}

$('langBtn').onclick = () => { lang = lang === 'zh' ? 'en' : 'zh'; try { localStorage.setItem('xyz_lang', lang); } catch {} applyLang(); doSearch(); initCosmos(); };
$('saveBtn').onclick = () => { if ($('note').value.trim()) importPayload('note.md', $('note').value); };
$('searchBtn').onclick = doSearch;
$('q').onkeydown = e => { if (e.key === 'Enter') doSearch(); };
$('drop').onclick = () => $('file').click();
$('drop').ondragover = e => { e.preventDefault(); $('drop').classList.add('over'); };
$('drop').ondragleave = () => $('drop').classList.remove('over');
$('drop').ondrop = async e => { e.preventDefault(); $('drop').classList.remove('over'); const f = e.dataTransfer.files[0]; if (f) importPayload(f.name, await f.text()); };
$('file').onchange = async e => { const f = e.target.files[0]; if (f) importPayload(f.name, await f.text()); };
$('clearBtn').onclick = () => { selected.clear(); updateBar(); doSearch(); };
$('copyBtn').onclick = () => copyEndpoint('/api/excerpt', '已复制安全交接摘录到剪贴板', 'Copied safe handoff excerpt to clipboard');
$('wisdomBtn').onclick = () => copyEndpoint('/api/wisdom-capsule', '已复制脱敏经验胶囊（邮箱/路径/电话/密钥已自动遮蔽）', 'Copied privacy-redacted Wisdom Capsule');
$('failedBtn').onclick = () => copyEndpoint('/api/failed-lesson', '已复制脱敏避坑反例胶囊（带证伪模板）', 'Copied privacy-redacted FailedLesson Capsule');
$('dismissTip').onclick = () => { $('keyTip').style.display = 'none'; try { localStorage.setItem('xyz_key_tip_seen', '1'); } catch {} };
try { if (localStorage.getItem('xyz_key_tip_seen') === '1') $('keyTip').style.display = 'none'; } catch {}

$('installCartBtn').onclick = () => $('cartFile').click();
$('cartFile').onchange = async e => {
  const f = e.target.files[0]; if (!f) return;
  $('cosmosMsg').textContent = lang === 'zh' ? '正在执行四重密码学验签…' : 'Verifying .xyz cryptographic capsule…';
  const r = await fetch('/api/cosmos/install?name=' + encodeURIComponent(f.name), { method: 'POST', headers: {'X-XYZ-Cartridge-Name': f.name}, body: await f.arrayBuffer() });
  e.target.value = '';
  if (!r.ok) { $('cosmosMsg').textContent = (lang === 'zh' ? '验签拒收（已熔断）：' : 'Rejected (fail-closed): ') + await r.text(); return; }
  const d = await r.json();
  $('cosmosMsg').textContent = T().cartOk(d);
  initCosmos();
};

async function initCosmos() {
  const r = await fetch('/api/cosmos/status');
  if (!r.ok) return;
  const d = await r.json();
  if (!d.attached) {
    $('cosmosMeta').textContent = T().cosmosNone;
    $('cosmosQueryRow').style.display = 'none';
    return;
  }
  $('cosmosQueryRow').style.display = 'flex';
  const carts = d.cartridges || [];
  const sel = $('cosmosCart');
  if (carts.length > 1) {
    sel.replaceChildren();
    const allOpt = document.createElement('option'); allOpt.value = ''; allOpt.textContent = T().allCarts(carts.length); sel.appendChild(allOpt);
    carts.forEach(c => { const o = document.createElement('option'); o.value = c.name; o.textContent = c.name + ' (' + c.nodes + ')'; sel.appendChild(o); });
    sel.style.display = 'inline-block';
  } else {
    sel.style.display = 'none';
  }
  $('cosmosMeta').textContent = (carts.length > 1 ? carts.length + '× · ' : '') + 'B ' + (d.b_reach && d.b_reach.Pct || '') + ' · ' + d.nodes + 'N/' + d.edges + 'E · Merkle ' + String(d.root_merkle_hex || '').slice(0, 12);
}

async function traceCosmos() {
  const q = $('cosmosTarget').value.trim(); if (!q) return;
  const out = $('cosmosOut'); out.replaceChildren();
  const cart = $('cosmosCart').value || '';
  const r = await fetch('/api/cosmos/path?mode=B&target=' + encodeURIComponent(q) + (cart ? '&capsule=' + encodeURIComponent(cart) : ''));
  if (!r.ok) { const e = document.createElement('div'); e.className = 'sub'; e.textContent = (lang === 'zh' ? '未找到或校验失败：' : 'Not found or verify failed: ') + await r.text(); out.appendChild(e); return; }
  const p = await r.json();
  const hitCart = r.headers.get('X-XYZ-Cartridge') || '';
  const hdr = document.createElement('div'); hdr.className = 'sub';
  hdr.textContent = (hitCart ? '[' + hitCart + '.xyz] ' : '') + p.Status + ' · ' + (p.Steps ? p.Steps.length : 0) + (lang === 'zh' ? ' 步' : ' steps') + (p.ViaPending ? ' (pending)' : '');
  out.appendChild(hdr);
  (p.Steps || []).forEach((s, i) => {
    const el = document.createElement('div'); el.className = 'item';
    const body = document.createElement('div'); body.className = 'item-body';
    const meta = document.createElement('div'); meta.className = 'meta';
    meta.textContent = '#' + (i + 1) + ' · ' + (s.Layer || '') + ' · ' + (s.Grade || '') + ' · ' + (s.Relation || '');
    const txt = document.createElement('div'); txt.className = 'text';
    txt.textContent = s.From + ' → ' + s.To + (s.How ? ' (' + s.How + ')' : '');
    body.append(meta, txt); el.appendChild(body); out.appendChild(el);
  });
}
$('keyWizBtn').onclick = () => { const c = $('keyWizCard'); c.style.display = c.style.display === 'none' ? 'block' : 'none'; };
$('genSharesBtn').onclick = async () => {
  const r = await fetch('/api/key/split', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}' });
  if (!r.ok) { $('keyWizMsg').textContent = await r.text(); return; }
  const d = await r.json(); const box = $('sharesOut'); box.replaceChildren();
  (d.shares || []).forEach((s, i) => { const el = document.createElement('div'); el.className = 'item'; el.textContent = 'Share #' + (i + 1) + ': ' + s; box.appendChild(el); });
  $('keyWizMsg').textContent = lang === 'zh' ? '请将 3 份分别抄录/存放在不同位置（任意 2 份即可恢复，单份零泄露）' : 'Store these 3 shares in separate places (any 2 recover your key; 1 reveals nothing).';
};
$('verifySharesBtn').onclick = async () => {
  const r = await fetch('/api/key/verify-recovery', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({share_a: $('shA').value, share_b: $('shB').value}) });
  if (!r.ok) { $('keyWizMsg').textContent = (lang === 'zh' ? '校验失败：' : 'Verify failed: ') + await r.text(); return; }
  const d = await r.json();
  $('keyWizMsg').textContent = d.matched ? (lang === 'zh' ? '验证通过：这两份份额可 100% 精确恢复当前主密钥' : 'Verified: these 2 shares recover your exact active vault key.') : (lang === 'zh' ? '不匹配：恢复出的密钥与当前库不一致' : 'Mismatch: recovered key does not match current vault.');
};
$('forgeToggleBtn').onclick = () => { const b = $('forgeBox'); b.style.display = b.style.display === 'none' ? 'block' : 'none'; };
async function runForge(download) {
  const name = $('forgeName').value.trim(), content = $('forgeText').value;
  if (!name || !content.trim()) { $('cosmosMsg').textContent = lang === 'zh' ? '请填写卡带名与因果条目' : 'Enter cartridge name and causal lines'; return; }
  const r = await fetch('/api/cosmos/pack', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({name, content, download}) });
  if (!r.ok) { $('cosmosMsg').textContent = (lang === 'zh' ? '铸造失败：' : 'Forge failed: ') + await r.text(); return; }
  if (download) {
    const blob = await r.blob(); const a = document.createElement('a'); a.href = URL.createObjectURL(blob); a.download = name.toLowerCase().replace(/[^a-z0-9_-]+/g, '-') + '.xyz'; a.click(); URL.revokeObjectURL(a.href);
    $('cosmosMsg').textContent = lang === 'zh' ? '已铸造、热插拔并导出 .xyz 因果卡带' : 'Forged, mounted & downloaded .xyz cartridge';
  } else {
    const d = await r.json(); $('cosmosMsg').textContent = T().cartOk(d);
  }
  initCosmos();
}
$('forgeMountBtn').onclick = () => runForge(false);
$('forgeDlBtn').onclick = () => runForge(true);
$('cosmosBtn').onclick = traceCosmos;
$('cosmosTarget').onkeydown = e => { if (e.key === 'Enter') traceCosmos(); };
applyLang();
doSearch();
initCosmos();
</script>
</body>
</html>`
