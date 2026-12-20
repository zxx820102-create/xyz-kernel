package main

const studioScript = `<script>
const I18N = {
  zh: {
    title: '{名}',
    sub: '存在这台电脑里，不联网也能用。',
    betaTitle: '这是内测版',
    beta: '请先别把唯一的一份存在这里：这台电脑坏了，或者钥匙丢了，这里的东西就找不回来。坐到这台已登录电脑前的人，都能打开这一页、看到里面的东西。',
    betaAck: '我知道这是内测',
    betaFirst: '先读上面的内测说明，点「我知道这是内测」，才能存。',
    betaOk: '好的，现在可以存了。内测说明会一直留在上面。',
    more: '更多（给懂电脑的人）',
    connectAI: '连接我的 AI',
    connectAITitle: '接入你的 AI（Claude Desktop / Cursor / Windsurf / Codex）：数据存在本机；你让 AI 读到的内容会发给那家 AI 服务。',
    copyAICfg: '复制 MCP 配置 JSON',
    tip: '备份钥匙：钥匙丢了，这里的东西就打不开了。可以用右边的向导抄 3 份恢复份额（旧格式，以后升级要重抄）。',
    keyWiz: '2-of-3 备份向导',
    keyWizTitle: '2-of-3 恢复份额与演练（份额只显示在这一页，请抄在纸上分开放）',
    genShares: '生成 3 份恢复份额',
    verifyShares: '验证能否恢复钥匙',
    dismiss: '知道了',
    drop: '把文字文件拖到这里，或点这里选一个（聊天记录导出、.txt、.md 都行；一样的内容会跳过）',
    notePh: '也可以直接在这里记下一段想法、决定或从任意 AI 复制过来的段落…',
    noteLabel: '要记下的内容',
    srcLabel: '这段内容来自哪里',
    searchLabel: '搜索记忆',
    aiCfgLabel: 'MCP 配置 JSON（只读，可复制）',
    shareALabel: '恢复份额 A',
    shareBLabel: '恢复份额 B',
    forgeNameLabel: '卡带名',
    forgeTextLabel: '因果内容，每行一条',
    cartLabel: '选择卡带',
    cosmosLabel: '要追溯的节点名或 ID',
    emptyNote: '框里还是空的，先写点内容再保存。',
    pick: s => '选中这条：' + s,
    save: '存到这台电脑里',
    cosmosTitle: '因果卡带尺（公开只读 · .xyz 已验真）',
    cosmosNone: '尚未挂载因果卡带（点右侧即可一键装载示范卡带或安装 .xyz）',
    starterCart: '装载示范卡带',
    forgeToggle: '铸造 .xyz 卡带',
    forgeMount: '铸造并挂载',
    forgeDl: '铸造并导出 .xyz',
    forgeNamePh: '卡带名（如 physics / clinic / family）',
    forgeTextPh: '每行一条因果：起点 -> 终点 | 机制说明 | 来源（或直接粘贴 16 列标准 TSV）',
    installCart: '安装 .xyz 卡带',
    cosmosPh: '输入任意节点名或 ID，离线追溯完整因果链…',
    trace: '追溯因果链',
    searchPh: '找一句存过的话…',
    search: '搜索',
    all: '全部',
    empty: '暂无匹配记录。',
    emptyFirst: '这里还什么都没有：在上面写一句，点「存到这台电脑里」（也可以按 Cmd/Ctrl+Enter）。',
    copy: '复制选中的内容',
    wisdom: '复制成经验摘要',
    failed: '复制成避坑摘要',
    clear: '取消勾选',
    forgetOne: s => '忘记这条：' + s,
    forgetAsk: s => '要忘记的是这一条：「' + s + '」\n\n',
    forgot: n => n > 0 ? '已忘记 ' + n + ' 条。' : '没有找到这一条，可能已经忘记过了。',
    allCarts: n => '全部卡带 (' + n + ' · 自动匹配)',
    stats: (v, t) => t + ' 条',
    sel: n => '已勾选 ' + n + ' 条',
    notText: '这像是一段音频、图片或视频，现在还存不了原声，先没有存。',
    forgotten: (n, hits) => '这句已删除。库里还剩 ' + n + ' 条；再搜这句：' + hits + ' 条' + (hits ? '（别的来源里还存着一模一样的一句）' : '') + '。',
    cartOk: d => '验签通过并已热插拔卡带：' + d.name + '.xyz（' + d.nodes + ' 节点 / ' + d.edges + ' 边，Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + '）'
  },
  en: {
    title: '{NAME}',
    sub: 'Kept on this computer. Works without the internet.',
    betaTitle: 'This is a beta',
    beta: 'Please do not keep your only copy of anything here yet: if this computer breaks or the key is lost, what is here cannot be recovered. Anyone sitting at this logged-in computer can open this page and see what is inside.',
    betaAck: 'I understand this is a beta',
    betaFirst: 'Read the beta note above and press "I understand this is a beta" before saving.',
    betaOk: 'OK, you can save now. The beta note stays at the top.',
    more: 'More (for tech-savvy helpers)',
    connectAI: 'Connect My AI',
    connectAITitle: 'Connect your AI (Claude Desktop / Cursor / Windsurf / Codex): data is stored on this device; what you let the AI read is sent to that AI service.',
    copyAICfg: 'Copy MCP Config JSON',
    tip: 'Back up your key: if the key is lost, nothing here can be opened. The wizard on the right writes out 3 recovery shares (old format; copy them again after an upgrade).',
    keyWiz: '2-of-3 Backup Wizard',
    keyWizTitle: '2-of-3 Recovery Shares & Drill (shown only on this page; write them on paper and keep them apart)',
    genShares: 'Generate 3 Shares',
    verifyShares: 'Verify Recovery',
    dismiss: 'Got it',
    drop: 'Drop a text file here, or click to pick one (chat exports, .txt or .md; duplicates are skipped)',
    notePh: 'Or paste a thought, decision, or excerpt from any AI here…',
    noteLabel: 'Text to remember',
    srcLabel: 'Where this text comes from',
    searchLabel: 'Search memories',
    aiCfgLabel: 'MCP config JSON (read-only, copyable)',
    shareALabel: 'Recovery share A',
    shareBLabel: 'Recovery share B',
    forgeNameLabel: 'Cartridge name',
    forgeTextLabel: 'Causal edges, one per line',
    cartLabel: 'Choose cartridge',
    cosmosLabel: 'Node name or ID to trace',
    emptyNote: 'The box is empty. Write something first, then save.',
    pick: s => 'Select: ' + s,
    save: 'Save on this computer',
    cosmosTitle: 'Causal Cartridge Ruler (Public Read-Only · .xyz Verified)',
    cosmosNone: 'No cartridge mounted yet (load Starter Cartridge or install .xyz)',
    starterCart: 'Load Starter Cartridge',
    forgeToggle: 'Forge .xyz Cartridge',
    forgeMount: 'Forge & Mount',
    forgeDl: 'Forge & Download .xyz',
    forgeNamePh: 'Cartridge name (e.g. physics / clinic / family)',
    forgeTextPh: 'One causal edge per line: From -> To | Mechanism | Source (or paste 16-col TSV)',
    installCart: 'Install .xyz Cartridge',
    cosmosPh: 'Enter any node name or ID to trace its verified causal chain offline…',
    trace: 'Trace Chain',
    searchPh: 'Find something you saved…',
    search: 'Search',
    all: 'All',
    empty: 'No matching records.',
    emptyFirst: 'Nothing here yet: write something above and press "Save on this computer" (or Cmd/Ctrl+Enter).',
    copy: 'Copy selected',
    wisdom: 'Copy as lesson summary',
    failed: 'Copy as pitfall summary',
    clear: 'Clear selection',
    forgetOne: s => 'Forget: ' + s,
    forgetAsk: s => 'You are about to forget: "' + s + '"\n\n',
    forgot: n => n > 0 ? 'Forgotten: ' + n + '.' : 'Not found. It may already be forgotten.',
    allCarts: n => 'All Cartridges (' + n + ' · Auto)',
    stats: (v, t) => t + ' items',
    sel: n => n + ' selected',
    notText: 'This looks like audio, an image or a video. Voice recordings cannot be stored yet, so nothing was saved.',
    forgotten: (n, hits) => 'Deleted. ' + n + ' left in the vault; searching this sentence again finds ' + hits + (hits ? ' (an identical sentence is still stored from another source)' : '') + '.',
    cartOk: d => 'Verified & hot-plugged ' + d.name + '.xyz (' + d.nodes + ' nodes / ' + d.edges + ' edges, Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + ')'
  }
};
let lang = (function() {
  try { const s = localStorage.getItem('xyz_lang'); if (s === 'zh' || s === 'en') return s; } catch {}
  return (navigator.language || 'zh').toLowerCase().startsWith('zh') ? 'zh' : 'en';
})();
let activeSrc = '', selected = new Set(), forgetVersion = 0;
let betaAck = false; // page memory only: asked again every time the page opens (RED P0-2)
const $ = id => document.getElementById(id);
const T = () => I18N[lang];
const brief = s => { s = String(s || '').replace(/\s+/g, ' ').trim(); return s.length > 30 ? s.slice(0, 30) + '…' : s; };

function applyLang() {
  const t = T();
  document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
  document.title = t.title;
  $('tTitle').textContent = t.title;
  $('tBetaTitle').textContent = t.betaTitle;
  $('tBeta').textContent = t.beta;
  $('betaAckBtn').textContent = t.betaAck;
  $('moreBtn').textContent = t.more;
  $('tSub').textContent = t.sub;
  $('connectAIBtn').textContent = t.connectAI;
  $('tConnectAI').textContent = t.connectAITitle;
  $('copyAICfgBtn').textContent = t.copyAICfg;
  $('tKeyTip').innerHTML = t.tip;
  $('keyWizBtn').textContent = t.keyWiz;
  $('tKeyWiz').textContent = t.keyWizTitle;
  $('genSharesBtn').textContent = t.genShares;
  $('verifySharesBtn').textContent = t.verifyShares;
  $('dismissTip').textContent = t.dismiss;
  $('drop').textContent = t.drop;
  $('note').placeholder = t.notePh;
  $('note').setAttribute('aria-label', t.noteLabel);
  $('src').setAttribute('aria-label', t.srcLabel);
  $('q').setAttribute('aria-label', t.searchLabel);
  $('aiCfgOut').setAttribute('aria-label', t.aiCfgLabel);
  $('shA').setAttribute('aria-label', t.shareALabel);
  $('shB').setAttribute('aria-label', t.shareBLabel);
  $('forgeName').setAttribute('aria-label', t.forgeNameLabel);
  $('forgeText').setAttribute('aria-label', t.forgeTextLabel);
  $('cosmosCart').setAttribute('aria-label', t.cartLabel);
  $('cosmosTarget').setAttribute('aria-label', t.cosmosLabel);
  $('saveBtn').textContent = t.save;
  $('tCosmosTitle').textContent = t.cosmosTitle;
  $('starterCartBtn').textContent = t.starterCart;
  $('forgeToggleBtn').textContent = t.forgeToggle;
  $('forgeMountBtn').textContent = t.forgeMount;
  $('forgeDlBtn').textContent = t.forgeDl;
  $('forgeName').placeholder = t.forgeNamePh;
  $('forgeText').placeholder = t.forgeTextPh;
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

async function forgetMemory(id, button, noReceipt, text) {
  if (!confirm(T().forgetAsk(brief(text)) + (lang === 'zh' ? '` + forgetWarning + `' : '` + forgetWarningEN + `'))) return;
  button.disabled = true;
  try {
    const r = await fetch('/api/forget', {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({id, confirm: true, no_receipt: noReceipt})
    });
    if (!r.ok) { $('msg').textContent = await r.text(); return; }
    const j = await r.json();
    forgetVersion++;
    selected.delete(id);
    $('msg').textContent = T().forgot(j.forgotten);
    $('list').replaceChildren();
    updateBar();
    await doSearch();
    // forgotten:0 (e.g. another tab already deleted it): keep "not found", never say deleted.
    if (!(j.forgotten > 0)) return;
    // Search the deleted sentence again for real, then say what came back.
    const version = forgetVersion;
    const c = await fetch('/api/search?q=' + encodeURIComponent(text.slice(0, 200)));
    if (!c.ok || version !== forgetVersion) return;
    const d = await c.json();
    const hits = (d.matches || []).filter(m => m.id === id || m.text === text).length;
    $('msg').textContent = T().forgotten(d.total, hits);
  } catch (e) { $('msg').textContent = e.message; }
  finally { button.disabled = false; }
}

async function doSearch() {
  const version = forgetVersion;
  const r = await fetch('/api/search?q=' + encodeURIComponent($('q').value) + '&source=' + encodeURIComponent(activeSrc));
  if (!r.ok) return;
  const d = await r.json();
  if (version !== forgetVersion) return;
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
    const empty = document.createElement('div'); empty.className = 'sub'; empty.textContent = d.total === 0 ? T().emptyFirst : T().empty; l.appendChild(empty); return;
  }
  d.matches.forEach(m => {
    const el = document.createElement('div'); el.className = 'item';
    const cb = document.createElement('input'); cb.type = 'checkbox'; cb.checked = selected.has(m.id);
    cb.setAttribute('aria-label', T().pick(brief(m.text)));
    cb.onchange = () => { if (cb.checked) selected.add(m.id); else selected.delete(m.id); updateBar(); };
    const body = document.createElement('div'); body.className = 'item-body';
    const meta = document.createElement('div'); meta.className = 'meta';
    const s = document.createElement('span'); s.className = 'badge'; s.textContent = m.source;
    const role = document.createElement('span'); role.textContent = m.role;
    const forget = document.createElement('button');
    forget.type = 'button'; forget.className = 'soft forget';
    forget.textContent = lang === 'zh' ? '忘记' : 'Forget';
    forget.setAttribute('aria-label', T().forgetOne(brief(m.text)));
    const omit = document.createElement('input'); omit.type = 'checkbox';
    const label = document.createElement('label');
    label.append(omit, lang === 'zh' ? '不留回执' : 'No receipt');
    forget.onclick = () => forgetMemory(m.id, forget, omit.checked, m.text);
    meta.append(s, role, forget, label);
    const txt = document.createElement('div'); txt.className = 'text'; txt.textContent = m.text;
    body.append(meta, txt); el.append(cb, body); l.appendChild(el);
  });
}

function updateBar() {
  $('selCount').textContent = T().sel(selected.size);
  $('bar').classList.toggle('show', selected.size > 0);
}

async function importPayload(filename, content) {
  if (!betaAck) { $('msg').textContent = T().betaFirst; $('betaAckBtn').focus(); return; }
  $('msg').textContent = '';
  const r = await fetch('/api/import', {
    method: 'POST', headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({source: $('src').value, filename, content})
  });
  if (r.status === 415) { $('msg').textContent = T().notText; return; }
  if (!r.ok) { $('msg').textContent = (lang === 'zh' ? '导入失败：' : 'Import failed: ') + await r.text(); return; }
  const j = await r.json();
  $('msg').textContent = lang === 'zh'
    ? '存好了 ' + j.added + ' 条（一样的跳过 ' + j.skipped_dup + ' 条）。这是一份副本，原件请别删。'
    : 'Saved ' + j.added + ' (' + j.skipped_dup + ' duplicates skipped). This is a copy; keep your original.';
  $('note').value = '';
  doSearch();
}

const mediaExt = /\.(wav|mp3|m4a|aac|amr|silk|ogg|oga|opus|flac|aiff?|caf|wma|webm|mp4|mov|avi|mkv|png|jpe?g|gif|webp|heic|heif|bmp|tiff?)$/i;
function isMedia(f) { return /^(audio|image|video)\//.test(f.type || '') || mediaExt.test(f.name || ''); }

// Look at the file before reading it as text: audio read as text turns into garbage.
async function importFile(f) {
  if (isMedia(f)) { $('msg').textContent = T().notText; return; }
  importPayload(f.name, await f.text());
}

async function copyEndpoint(url, okZh, okEn) {
  const version = forgetVersion;
  const r = await fetch(url, { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [...selected]}) });
  const text = await r.text();
  if (version !== forgetVersion) return;
  if (!r.ok) { $('msg').textContent = (lang === 'zh' ? '操作失败：' : 'Failed: ') + text; return; }
  try { await navigator.clipboard.writeText(text); if (version === forgetVersion) $('msg').textContent = lang === 'zh' ? okZh : okEn; }
  catch { if (version === forgetVersion) $('msg').textContent = text; }
}

$('langBtn').onclick = () => { lang = lang === 'zh' ? 'en' : 'zh'; try { localStorage.setItem('xyz_lang', lang); } catch {} applyLang(); doSearch(); initCosmos(); };
$('saveBtn').onclick = () => { if (!$('note').value.trim()) { $('msg').textContent = T().emptyNote; return; } importPayload('note.md', $('note').value); };
$('note').onkeydown = e => { if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && $('note').value.trim()) importPayload('note.md', $('note').value); };
$('searchBtn').onclick = doSearch;
$('q').onkeydown = e => { if (e.key === 'Enter') doSearch(); };
$('drop').onclick = () => $('file').click();
$('drop').ondragover = e => { e.preventDefault(); $('drop').classList.add('over'); };
$('drop').ondragleave = () => $('drop').classList.remove('over');
$('drop').ondrop = e => { e.preventDefault(); $('drop').classList.remove('over'); const f = e.dataTransfer.files[0]; if (f) importFile(f); };
$('file').onchange = e => { const f = e.target.files[0]; e.target.value = ''; if (f) importFile(f); };
$('clearBtn').onclick = () => { selected.clear(); updateBar(); doSearch(); };
$('copyBtn').onclick = () => copyEndpoint('/api/excerpt', '已复制。发给别人之前，请自己再看一遍。', 'Copied. Read it over yourself before sending it to anyone.');
$('wisdomBtn').onclick = () => copyEndpoint('/api/wisdom-capsule', '已复制。会尽量遮掉邮箱、路径、电话、密钥，发出去之前请自己再看一遍。', 'Copied. Emails, paths, phone numbers and keys are masked where found; read it over before sending.');
$('failedBtn').onclick = () => copyEndpoint('/api/failed-lesson', '已复制避坑摘要（带证伪模板）。发出去之前请自己再看一遍。', 'Copied pitfall summary (with a falsification template). Read it over before sending.');
$('betaAckBtn').onclick = () => { betaAck = true; $('betaAckBtn').hidden = true; $('msg').textContent = T().betaOk; $('note').focus(); };
$('moreBtn').onclick = () => {
  const open = $('moreBtn').getAttribute('aria-expanded') !== 'true';
  $('moreBtn').setAttribute('aria-expanded', String(open));
  ['connectAIBtn', 'keyTip', 'cosmosCard', 'connectAICard', 'keyWizCard'].forEach(id => { $(id).hidden = !open; });
};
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
  const chips = $('cosmosChips'); chips.replaceChildren();
  if (carts.some(c => c.name === 'starter-science')) {
    ['本机主权AI协同', '可验真因果卡带', '负知识避坑胶囊'].forEach(label => {
      const b = document.createElement('button'); b.className = 'soft'; b.textContent = '→ ' + label;
      b.onclick = () => { $('cosmosTarget').value = label; traceCosmos(); };
      chips.appendChild(b);
    });
    chips.style.display = 'flex';
  } else {
    chips.style.display = 'none';
  }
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
    body.append(meta, txt); el.append(body); out.appendChild(el);
  });
}
$('keyWizBtn').onclick = () => { const c = $('keyWizCard'); c.style.display = c.style.display === 'none' ? 'block' : 'none'; };
$('genSharesBtn').onclick = async () => {
  const r = await fetch('/api/key/split', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}' });
  if (!r.ok) { $('keyWizMsg').textContent = await r.text(); return; }
  const d = await r.json(); const box = $('sharesOut'); box.replaceChildren();
  (d.shares || []).forEach((s, i) => { const el = document.createElement('div'); el.className = 'item'; el.textContent = 'Share #' + (i + 1) + ': ' + s; box.appendChild(el); });
  $('keyWizMsg').textContent = lang === 'zh' ? '请把 3 份分别抄下来放在不同地方：任意 2 份能恢复钥匙，只有 1 份恢复不了。' : 'Store these 3 shares in separate places: any 2 recover your key; 1 alone cannot.';
};
$('verifySharesBtn').onclick = async () => {
  const r = await fetch('/api/key/verify-recovery', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({share_a: $('shA').value, share_b: $('shB').value}) });
  if (!r.ok) { $('keyWizMsg').textContent = (lang === 'zh' ? '校验失败：' : 'Verify failed: ') + await r.text(); return; }
  const d = await r.json();
  $('keyWizMsg').textContent = d.matched ? (lang === 'zh' ? '验证通过：这两份能恢复出现在用的钥匙。' : 'Verified: these 2 shares recover your current key.') : (lang === 'zh' ? '不匹配：恢复出的密钥与当前库不一致' : 'Mismatch: recovered key does not match current vault.');
};
$('starterCartBtn').onclick = async () => {
  const r = await fetch('/api/cosmos/starter', { method: 'POST' });
  if (!r.ok) { $('cosmosMsg').textContent = await r.text(); return; }
  const d = await r.json(); $('cosmosMsg').textContent = T().cartOk(d); initCosmos();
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
$('connectAIBtn').onclick = async () => {
  const card = $('connectAICard');
  const show = card.style.display === 'none';
  card.style.display = show ? 'block' : 'none';
  if (!show) return;
  $('aiCfgOut').value = '';
  $('aiCfgMsg').textContent = '';
  $('copyAICfgBtn').disabled = true;
  $('connectAIBtn').disabled = true;
  try {
    const r = await fetch('/api/mcp-config');
    if (!r.ok) throw new Error('MCP config unavailable');
    $('aiCfgOut').value = await r.text();
    $('copyAICfgBtn').disabled = false;
    $('aiCfgMsg').textContent = lang === 'zh' ? '粘贴到 Claude Desktop / Cursor 的 MCP 配置文件即可生效（含本地无锚点哈希链审计）' : 'Paste into Claude Desktop / Cursor MCP config (local unanchored hash-chain audit pre-enabled).';
  } catch {
    $('aiCfgMsg').textContent = lang === 'zh' ? '无法获取 MCP 配置，请重新打开记忆室再试。' : 'Could not load the MCP config. Reopen Studio and try again.';
  } finally {
    $('connectAIBtn').disabled = false;
  }
};
$('copyAICfgBtn').onclick = async () => {
  try { await navigator.clipboard.writeText($('aiCfgOut').value); $('aiCfgMsg').textContent = lang === 'zh' ? '已复制 MCP 配置 JSON 到剪贴板' : 'Copied MCP config JSON to clipboard'; }
  catch { $('aiCfgMsg').textContent = lang === 'zh' ? '请手动全选复制上方 JSON' : 'Select and copy the JSON above'; }
};
$('cosmosBtn').onclick = traceCosmos;
$('cosmosTarget').onkeydown = e => { if (e.key === 'Enter') traceCosmos(); };
applyLang();
doSearch();
initCosmos();
</script>
</body>
</html>`
