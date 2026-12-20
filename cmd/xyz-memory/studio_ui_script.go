package main

const studioScript = `<script>
const I18N = {
  zh: {
    title: 'XYZ 主权记忆室',
    sub: '仅本机 127.0.0.1 运行 · 本地 AES-256-GCM 自动多卷加密 · 数据存在本机',
    connectAI: '连接我的 AI',
    connectAITitle: '一键接入你的 AI（Claude Desktop / Cursor / Windsurf / Codex）· 数据存在本机；你让 AI 读到的内容会发给那家 AI 服务 · 本地哈希链审计',
    copyAICfg: '复制 MCP 配置 JSON',
    tip: '防丢提醒：可点击右侧免终端生成 2-of-3 离线恢复份额并现场演练验证（丢钥匙将无法解密）。分卷已采用无冲突命名，可直接放进网盘/Syncthing 跨设备同步。',
    keyWiz: '2-of-3 备份向导',
    keyWizTitle: '2-of-3 离线防丢份额与恢复演练（仅本机内存，永不入网）',
    genShares: '生成 3 份恢复份额',
    verifyShares: '验证能否恢复钥匙',
    dismiss: '知道了',
    drop: '拖入 ChatGPT / Claude 的 conversations.json、.jsonl、.md 或 .txt 文件，或点击选择（自动去重、按卷加密）',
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
    save: '加密收入本地记忆库',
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
    searchPh: '跨所有加密卷即时搜索关键词…',
    dateFromLabel: '起始日期（按入库时间）',
    dateToLabel: '结束日期（含当天）',
    ctxLabel: '命中处前后各留多少字',
    ctxOpts: ['前后各 100 字', '前后各 200 字', '前后各 400 字', '整条全文'],
    dateNote: '日期按这条记录入库（卷封存）的时间算，不是它最初写下的时间；旧版本存的记录没有时间。',
    aroundBtn: '看前后',
    aroundOne: s => '看这条前后的记录：' + s,
    backBtn: '回到搜索结果',
    thisOne: '这条',
    timeUnknown: '时间不明',
    showFull: '展开全文',
    showSnippet: '收起',
    shown: (n, total) => '共 ' + total + ' 条匹配，显示前 ' + n + ' 条。',
    undated: n => '另有 ' + n + ' 条旧记录没有时间，没列入日期窗。',
    aroundNote: '这是按入库顺序排的前后相邻记录。',
    search: '搜索',
    all: '全部',
    empty: '暂无匹配记录。',
    emptyFirst: '还没有加密记忆：在上方粘贴想法（Cmd/Ctrl+Enter 保存），或拖入 ChatGPT / Claude 导出文件。',
    copy: '复制安全交接摘录',
    wisdom: '提炼脱敏经验胶囊',
    failed: '提炼避坑反例胶囊',
    clear: '取消勾选',
    forgetOne: s => '忘记这条：' + s,
    forgetAsk: s => '要忘记的是这一条：「' + s + '」\n\n',
    forgot: n => n > 0 ? '已忘记 ' + n + ' 条。' : '没有找到这一条，可能已经忘记过了。',
    allCarts: n => '全部卡带 (' + n + ' · 自动匹配)',
    stats: (v, t) => v + ' 卷 · ' + t + ' 条 · 存在本机',
    sel: n => '已勾选 ' + n + ' 条',
    notText: '这像是一段音频、图片或视频，现在还存不了原声，先没有存。',
    forgotten: (n, hits) => '这句已删除。库里还剩 ' + n + ' 条；再搜这句：' + hits + ' 条' + (hits ? '（别的来源里还存着一模一样的一句）' : '') + '。',
    cartOk: d => '验签通过并已热插拔卡带：' + d.name + '.xyz（' + d.nodes + ' 节点 / ' + d.edges + ' 边，Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + '）'
  },
  en: {
    title: 'XYZ Sovereign Memory Studio',
    sub: 'Loopback 127.0.0.1 only · Local AES-256-GCM encrypted volumes · Data is stored on this device',
    connectAI: 'Connect My AI',
    connectAITitle: 'Connect Your AI (Claude Desktop / Cursor / Windsurf / Codex) · Data is stored on this device; what you let the AI read is sent to that AI service · Local hash-chain audit',
    copyAICfg: 'Copy MCP Config JSON',
    tip: 'Backup reminder: click the zero-terminal 2-of-3 Backup Wizard on the right to generate and drill offline recovery shares. Immutable volume names sync conflict-free via iCloud / Dropbox / Syncthing.',
    keyWiz: '2-of-3 Backup Wizard',
    keyWizTitle: '2-of-3 Offline Recovery Shares & Drill (In-Memory Only, Never Uploaded)',
    genShares: 'Generate 3 Shares',
    verifyShares: 'Verify Recovery',
    dismiss: 'Got it',
    drop: 'Drop ChatGPT / Claude conversations.json, .jsonl, .md, or .txt here, or click to pick (deduplicated & encrypted)',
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
    save: 'Encrypt into Local Vault',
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
    searchPh: 'Search across all encrypted volumes…',
    dateFromLabel: 'From date (by time saved)',
    dateToLabel: 'To date (inclusive)',
    ctxLabel: 'Characters kept around each hit',
    ctxOpts: ['100 characters each side', '200 characters each side', '400 characters each side', 'Whole text'],
    dateNote: 'Dates are when a record entered the vault (volume sealed), not when it was first written; records saved by older versions have no time.',
    aroundBtn: 'Nearby',
    aroundOne: s => 'Show records next to: ' + s,
    backBtn: 'Back to results',
    thisOne: 'This one',
    timeUnknown: 'time unknown',
    showFull: 'Show full text',
    showSnippet: 'Collapse',
    shown: (n, total) => total + ' matches, showing the first ' + n + '.',
    undated: n => n + ' older records have no time and were left out of the date window.',
    aroundNote: 'Neighbouring records in the order they entered the vault.',
    search: 'Search',
    all: 'All',
    empty: 'No matching records.',
    emptyFirst: 'No encrypted memories yet: paste a note above (Cmd/Ctrl+Enter to save) or drop a ChatGPT / Claude export.',
    copy: 'Copy Safe Handoff',
    wisdom: 'Distill Wisdom Capsule',
    failed: 'Distill FailedLesson',
    clear: 'Clear selection',
    forgetOne: s => 'Forget: ' + s,
    forgetAsk: s => 'You are about to forget: "' + s + '"\n\n',
    forgot: n => n > 0 ? 'Forgotten: ' + n + '.' : 'Not found. It may already be forgotten.',
    allCarts: n => 'All Cartridges (' + n + ' · Auto)',
    stats: (v, t) => v + ' vols · ' + t + ' items · stored on this device',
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
let activeSrc = '', aroundId = '', selected = new Set(), forgetVersion = 0;
const $ = id => document.getElementById(id);
const T = () => I18N[lang];
const brief = s => { s = String(s || '').replace(/\s+/g, ' ').trim(); return s.length > 30 ? s.slice(0, 30) + '…' : s; };

function applyLang() {
  const t = T();
  document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
  $('tTitle').textContent = t.title;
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
  $('dateFrom').setAttribute('aria-label', t.dateFromLabel);
  $('dateTo').setAttribute('aria-label', t.dateToLabel);
  $('ctxSel').setAttribute('aria-label', t.ctxLabel);
  Array.from($('ctxSel').options).forEach((o, i) => { o.textContent = t.ctxOpts[i]; });
  $('dateNote').textContent = t.dateNote;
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
  let url = '/api/search?q=' + encodeURIComponent($('q').value) + '&source=' + encodeURIComponent(activeSrc) + '&context=' + encodeURIComponent($('ctxSel').value);
  if ($('dateFrom').value) url += '&from=' + encodeURIComponent($('dateFrom').value);
  if ($('dateTo').value) url += '&to=' + encodeURIComponent($('dateTo').value);
  if (aroundId) url = '/api/search?context=' + encodeURIComponent($('ctxSel').value) + '&around=' + encodeURIComponent(aroundId) + '&k=5';
  const r = await fetch(url);
  const note = $('searchNote');
  if (!r.ok) {
    if (aroundId) { aroundId = ''; return doSearch(); }
    note.textContent = r.status === 400 ? await r.text() : '';
    return;
  }
  const d = await r.json();
  if (version !== forgetVersion) return;
  note.replaceChildren();
  const notes = [];
  if (aroundId) notes.push(T().aroundNote);
  else if (d.matched > (d.matches || []).length) notes.push(T().shown(d.matches.length, d.matched));
  if (d.undated) notes.push(T().undated(d.undated));
  note.append(notes.join(' '));
  if (aroundId) {
    const back = document.createElement('button'); back.type = 'button'; back.className = 'soft';
    back.textContent = T().backBtn;
    back.onclick = () => { aroundId = ''; doSearch(); };
    note.append(' ', back);
  }
  $('stats').textContent = T().stats(d.volumes, d.total);
  const f = $('filters'); f.replaceChildren();
  const sources = [['', T().all + ' (' + d.total + ')']];
  for (const [k, v] of Object.entries(d.by_source || {})) sources.push([k, k + ' (' + v + ')']);
  sources.forEach(([k, label]) => {
    const b = document.createElement('button');
    b.className = 'soft' + (activeSrc === k ? ' active' : '');
    b.textContent = label;
    b.onclick = () => { activeSrc = k; aroundId = ''; doSearch(); };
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
    const role = document.createElement('span'); role.textContent = m.role + ' · ' + m.volume;
    const when = document.createElement('span');
    when.textContent = m.time ? new Date(m.time).toLocaleString(lang === 'zh' ? 'zh-CN' : 'en-GB', { dateStyle: 'medium', timeStyle: 'short' }) : T().timeUnknown;
    if (m.self) { el.classList.add('self'); el.setAttribute('aria-current', 'true'); when.textContent += ' · ' + T().thisOne; }
    const near = document.createElement('button');
    near.type = 'button'; near.className = 'soft around';
    near.textContent = T().aroundBtn;
    near.setAttribute('aria-label', T().aroundOne(brief(m.text)));
    near.onclick = () => { aroundId = m.id; doSearch(); };
    const forget = document.createElement('button');
    forget.type = 'button'; forget.className = 'soft forget';
    forget.textContent = lang === 'zh' ? '忘记' : 'Forget';
    forget.setAttribute('aria-label', T().forgetOne(brief(m.text)));
    const omit = document.createElement('input'); omit.type = 'checkbox';
    const label = document.createElement('label');
    label.append(omit, lang === 'zh' ? '不留回执' : 'No receipt');
    forget.onclick = () => forgetMemory(m.id, forget, omit.checked, m.text);
    meta.append(s, role, when, near, forget, label);
    const txt = document.createElement('div'); txt.className = 'text';
    const fill = whole => {
      txt.replaceChildren();
      if (whole || !m.snippet) { txt.append(m.text); return; }
      m.snippet.forEach(sp => {
        if (!sp.h) { txt.append(sp.t); return; }
        const mk = document.createElement('mark'); mk.textContent = sp.t; txt.appendChild(mk);
      });
    };
    fill(false);
    body.append(meta, txt);
    if (m.cut) {
      let whole = false;
      const more = document.createElement('button'); more.type = 'button'; more.className = 'soft text-more';
      more.textContent = T().showFull;
      more.onclick = () => { whole = !whole; fill(whole); more.textContent = whole ? T().showSnippet : T().showFull; };
      body.append(more);
    } el.append(cb, body); l.appendChild(el);
  });
}

function updateBar() {
  $('selCount').textContent = T().sel(selected.size);
  $('bar').classList.toggle('show', selected.size > 0);
}

async function importPayload(filename, content) {
  $('msg').textContent = '';
  const r = await fetch('/api/import', {
    method: 'POST', headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({source: $('src').value, filename, content})
  });
  if (r.status === 415) { $('msg').textContent = T().notText; return; }
  if (!r.ok) { $('msg').textContent = (lang === 'zh' ? '导入失败：' : 'Import failed: ') + await r.text(); return; }
  const j = await r.json();
  $('msg').textContent = lang === 'zh'
    ? '已加密收入 ' + j.added + ' 条（跳过重复 ' + j.skipped_dup + ' 条，新写 ' + j.volumes_written + ' 卷）'
    : 'Encrypted ' + j.added + ' records (' + j.skipped_dup + ' dup skipped, ' + j.volumes_written + ' vol written)';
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
$('searchBtn').onclick = () => { aroundId = ''; doSearch(); };
$('q').onkeydown = e => { if (e.key === 'Enter') { aroundId = ''; doSearch(); } };
['dateFrom', 'dateTo', 'ctxSel'].forEach(id => { $(id).onchange = () => { doSearch(); }; });
$('drop').onclick = () => $('file').click();
$('drop').ondragover = e => { e.preventDefault(); $('drop').classList.add('over'); };
$('drop').ondragleave = () => $('drop').classList.remove('over');
$('drop').ondrop = e => { e.preventDefault(); $('drop').classList.remove('over'); const f = e.dataTransfer.files[0]; if (f) importFile(f); };
$('file').onchange = e => { const f = e.target.files[0]; e.target.value = ''; if (f) importFile(f); };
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
  $('keyWizMsg').textContent = lang === 'zh' ? '请将 3 份分别抄录/存放在不同位置（任意 2 份即可恢复，单份零泄露）' : 'Store these 3 shares in separate places (any 2 recover your key; 1 reveals nothing).';
};
$('verifySharesBtn').onclick = async () => {
  const r = await fetch('/api/key/verify-recovery', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({share_a: $('shA').value, share_b: $('shB').value}) });
  if (!r.ok) { $('keyWizMsg').textContent = (lang === 'zh' ? '校验失败：' : 'Verify failed: ') + await r.text(); return; }
  const d = await r.json();
  $('keyWizMsg').textContent = d.matched ? (lang === 'zh' ? '验证通过：这两份份额可 100% 精确恢复当前主密钥' : 'Verified: these 2 shares recover your exact active vault key.') : (lang === 'zh' ? '不匹配：恢复出的密钥与当前库不一致' : 'Mismatch: recovered key does not match current vault.');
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
