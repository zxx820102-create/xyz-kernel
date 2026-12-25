package main

const studioScriptLogic = `async function forgetMemory(id, button, noReceipt, text) {
  if (!confirm(T().forgetAsk(brief160(passages.get(id) || text)) + (text.length > 160 ? T().allOfIt(text.length) : '') + (lang === 'zh' ? '` + forgetWarning + `' : '` + forgetWarningEN + `') + (noReceipt ? T().noReceiptNote : ''))) return;
  button.disabled = true; button.textContent = T().forgetting; // a big vault takes seconds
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
    if (j.retold) $('msg').textContent += j.retold.map(U().retold).join('');
    if (j.again) $('msg').textContent += j.again.map(U().again).join('');
    if ($('q').value.trim() && lastMatched) $('msg').textContent += T().stillFound($('q').value.trim(), lastMatched);
  } catch (e) { lost(); $('msg').textContent = T().notDone; }
  finally { button.disabled = false; button.textContent = T().forgetBtn; }
}

// The program behind the page is gone (its window was closed). Nothing on the
// page works any more, and what is typed here is only here.
function lost() { $('lostBar').textContent = T().lost; $('lostBar').hidden = false; }
const passages = new Map(); // entry id -> the part of it a search shows
let lastMatched = 0;
// What to ask about before forgetting is the sentence that was searched for, not
// whatever the entry starts with.
function aroundHit(spans) {
  const hit = spans.findIndex(s => s.h);
  if (hit < 0) return spans.map(s => s.t).join('');
  const before = spans.slice(0, hit).map(s => s.t).join('');
  return (before.length > 40 ? '…' + before.slice(-40) : before) + spans.slice(hit).map(s => s.t).join('');
}

async function doSearch() {
  const version = forgetVersion;
  let url = '/api/search?q=' + encodeURIComponent($('q').value) + '&source=' + encodeURIComponent(activeSrc) + '&context=' + encodeURIComponent($('q').value.trim() ? $('ctxSel').value : 60);
  if ($('dateFrom').value) url += '&from=' + encodeURIComponent($('dateFrom').value);
  if ($('dateTo').value) url += '&to=' + encodeURIComponent($('dateTo').value);
  if (aroundId) url = '/api/search?context=' + encodeURIComponent($('ctxSel').value) + '&around=' + encodeURIComponent(aroundId) + '&k=5';
  let r;
  try { r = await fetch(url); } catch (_) { lost(); return; }
  const note = $('searchNote');
  if (!r.ok) {
    if (aroundId) { aroundId = ''; return doSearch(); }
    note.textContent = await r.text(); // say it: an empty page looks like lost memories
    return;
  }
  const d = await r.json();
  if (version !== forgetVersion) return;
  note.replaceChildren();
  const notes = [];
  if (aroundId) notes.push(T().aroundNote);
  else if (d.matched > (d.matches || []).length) notes.push(T().shown(d.matches.length, d.matched));
  else if (d.matched && $('q').value.trim()) notes.push(T().hits(d.matched));
  if (d.undated) notes.push(T().undated(d.undated));
  note.append(notes.join(' '));
  if (aroundId) {
    const back = document.createElement('button'); back.type = 'button'; back.className = 'soft';
    back.textContent = T().backBtn;
    back.onclick = () => { aroundId = ''; doSearch(); };
    note.append(' ', back);
  }
  $('stats').textContent = T().stats(d.volumes, d.total) +
    (d.receipts_unreadable ? ' · ' + T().receiptsUnreadable : '') +
    (d.repeated ? T().repeated(d.repeated) : '') +
    (d.hidden_volumes ? ' · ' + T().hiddenCopy(d.hidden_volumes.map(h => h.volume).join(', ')) : '');
  const f = $('filters'); f.replaceChildren();
  const sources = [['', T().all + ' (' + d.total + ')']];
  for (const [k, v] of Object.entries(d.by_source || {})) sources.push([k, sourceName(k) + ' (' + v + ')']);
  sources.forEach(([k, label]) => {
    const b = document.createElement('button');
    b.className = 'soft' + (activeSrc === k ? ' active' : '');
    b.textContent = label;
    b.onclick = () => { activeSrc = k; aroundId = ''; doSearch(); };
    f.appendChild(b);
  });
  const l = $('list'); l.replaceChildren(); passages.clear(); lastMatched = d.matched || 0;
  if (!d.matches || d.matches.length === 0) {
    const empty = document.createElement('div'); empty.className = 'sub'; empty.textContent = d.total === 0 ? T().emptyFirst : T().empty; l.appendChild(empty);
    if (d.total === 0) {
      // Empty vault: offer one example sentence for the one write box (#note); saving still goes through the normal Save button.
      const ex = document.createElement('button'); ex.type = 'button'; ex.className = 'soft'; ex.textContent = T().sampleBtn;
      ex.onclick = () => { $('note').value = T().sampleText; $('note').focus(); };
      l.appendChild(ex);
    }
    return;
  }
  d.matches.forEach(m => {
    if (m.snippet && $('q').value.trim()) passages.set(m.id, aroundHit(m.snippet));
    const el = document.createElement('div'); el.className = 'item';
    const cb = document.createElement('input'); cb.type = 'checkbox'; cb.checked = selected.has(m.id);
    cb.setAttribute('aria-label', T().pick(brief(m.text)));
    cb.onchange = () => { if (cb.checked) selected.add(m.id); else selected.delete(m.id); updateBar(); };
    const body = document.createElement('div'); body.className = 'item-body';
    const meta = document.createElement('div'); meta.className = 'meta';
    const s = document.createElement('span'); s.className = 'badge'; s.textContent = sourceName(m.source);
    const role = document.createElement('span'); role.textContent = T().who[m.role] || m.role; role.title = m.volume;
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
    forget.textContent = T().forgetBtn;
    forget.setAttribute('aria-label', T().forgetOne(brief(m.text)));
    const omit = document.createElement('input'); omit.type = 'checkbox';
    const label = document.createElement('label');
    label.append(omit, lang === 'zh' ? '不留回执' : 'No receipt');
    forget.onclick = () => forgetMemory(m.id, forget, omit.checked, m.text);
    const parts = [s, role];
    if (m.title) { const ti = document.createElement('span'); ti.textContent = '《' + m.title + '》'; parts.push(ti); }
    parts.push(when, near, forget, label);
    meta.append(...parts);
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
    markUpdate(m, el, body, meta);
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

const sourceName = s => ({ chatgpt: 'ChatGPT', claude: 'Claude', text: lang === 'zh' ? '笔记和文件' : 'notes and files' })[s] || s;

// What the black bar's buttons did is said in the bar: the message line may be far above.
function sayBar(text) { $('msg').textContent = text; $('selCount').textContent = text; }
async function copyEndpoint(url, okZh, okEn) {
  const version = forgetVersion;
  const r = await fetch(url, { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [...selected]}) });
  const text = await r.text();
  if (version !== forgetVersion) return;
  if (!r.ok) { sayBar((lang === 'zh' ? '操作失败：' : 'Failed: ') + text); return; }
  try { await navigator.clipboard.writeText(text); if (version === forgetVersion) sayBar(lang === 'zh' ? okZh : okEn); }
  catch { if (version === forgetVersion) { $('msg').textContent = text; $('msg').scrollIntoView({ block: 'center' }); } }
}

$('langBtn').onclick = () => { lang = lang === 'zh' ? 'en' : 'zh'; try { localStorage.setItem('xyz_lang', lang); } catch {} applyLang(); doSearch(); initCosmos(); };
$('saveBtn').onclick = () => { if (!$('note').value.trim()) { $('msg').textContent = T().emptyNote; return; } importPayload('note.md', $('note').value, '', true); };
$('note').onkeydown = e => { if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && $('note').value.trim()) importPayload('note.md', $('note').value, '', true); };
$('searchBtn').onclick = () => { aroundId = ''; doSearch(); };
$('q').onkeydown = e => { if (e.key === 'Enter') { aroundId = ''; doSearch(); } };
['dateFrom', 'dateTo', 'ctxSel'].forEach(id => { $(id).onchange = () => { doSearch(); }; });
$('drop').onclick = () => $('file').click();
$('drop').ondragover = e => { e.preventDefault(); $('drop').classList.add('over'); };
$('drop').ondragleave = () => $('drop').classList.remove('over');
$('drop').ondrop = e => { e.preventDefault(); $('drop').classList.remove('over'); importFiles(e.dataTransfer.files); };
$('file').onchange = e => { const picked = Array.from(e.target.files); e.target.value = ''; importFiles(picked); };
$('clearBtn').onclick = () => { selected.clear(); updateBar(); doSearch(); };
$('copyBtn').onclick = () => copyEndpoint('/api/excerpt', '已复制。发给别人之前，请自己再看一遍。', 'Copied. Read it over yourself before sending it to anyone.');
$('wisdomBtn').onclick = () => copyEndpoint('/api/wisdom-capsule', '已复制。会尽量遮掉邮箱、路径、电话、密钥，发出去之前请自己再看一遍。', 'Copied. Emails, paths, phone numbers and keys are masked where found; read it over before sending.');
$('failedBtn').onclick = () => copyEndpoint('/api/failed-lesson', '已复制避坑摘要（带证伪模板）。发出去之前请自己再看一遍。', 'Copied pitfall summary (with a falsification template). Read it over before sending.');
$('experienceBtn').onclick = () => copyEndpoint('/api/experience-card', '已复制经验卡。只遮掉了邮箱、路径、电话、证件和卡号、密码和密钥这几类；人名、地址等认不出来，原句那一列留空。发出去之前请自己逐字看一遍。', 'Copied the experience card. Only emails, paths, phone numbers, ID and card numbers, passwords and keys are masked; names and addresses are not recognised, and the quote column is left empty. Read every word before sending it.');
$('betaAckBtn').onclick = () => { betaAck = true; $('betaAckBtn').hidden = true; $('msg').textContent = T().betaOk; $('note').focus(); };
$('moreBtn').onclick = () => {
  const open = $('moreBtn').getAttribute('aria-expanded') !== 'true';
  $('moreBtn').setAttribute('aria-expanded', String(open));
  ['connectAIBtn', 'keyTip', 'cosmosCard', 'connectAICard', 'keyWizCard'].forEach(id => { $(id).hidden = !open; });
  renderIcon();
};
$('dismissTip').onclick = () => { $('keyTip').hidden = true; }; // 更多 brings it back: it is the page's only way to the key backup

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
  (d.shares || []).forEach((s, i) => { const el = document.createElement('div'); el.className = 'item'; el.tabIndex = 0; el.textContent = 'Share #' + (i + 1) + ': ' + s; box.appendChild(el); });
  askBackup();
  $('keyWizMsg').textContent = lang === 'zh' ? '这是钥匙的 3 份备份：钥匙丢了，任意 2 份能找回来，只有 1 份不行。这一套 3 份要一起用，别和以前抄的混：不是同一套拼不回来。\n' + d.guide_zh : 'These are 3 backup shares of your key: any 2 bring a lost key back; 1 alone cannot. Use these 3 as a set; shares from different sets do not fit together.\n' + d.guide_en;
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
    if (!r.ok) { $('aiCfgMsg').textContent = await r.text(); return; }
    $('aiCfgOut').value = await r.text();
    $('copyAICfgBtn').disabled = false;
    $('aiCfgMsg').textContent = T().aiCfgNext;
  } catch {
    $('aiCfgMsg').textContent = lang === 'zh' ? '无法获取 MCP 配置，请重新打开记忆室再试。' : 'Could not load the MCP config. Reopen Studio and try again.';
  } finally {
    $('connectAIBtn').disabled = false;
  }
};
$('claudeCodeBtn').onclick = async () => {
  const r = await fetch('/api/mcp-config?format=guide');
  if (!r.ok) { $('aiCfgMsg').textContent = await r.text(); return; }
  $('aiCfgOut').value = (await r.json()).claude_code.add_command;
  try { await navigator.clipboard.writeText($('aiCfgOut').value); $('aiCfgMsg').textContent = T().claudeCodeCopied; }
  catch { $('aiCfgMsg').textContent = T().claudeCodeManual; $('aiCfgOut').select(); }
};
$('copyAICfgBtn').onclick = async () => {
  try { await navigator.clipboard.writeText($('aiCfgOut').value); $('aiCfgMsg').textContent = T().aiCfgCopied + T().aiCfgNext; }
  catch { $('aiCfgMsg').textContent = T().aiCfgManual + T().aiCfgNext; }
};
$('cosmosBtn').onclick = traceCosmos;
$('cosmosTarget').onkeydown = e => { if (e.key === 'Enter') traceCosmos(); };
// The desktop icon: the page only shows what the server found; nothing is written until the button is pressed.
function renderIcon() {
  const t = T(), s = iconInfo.state;
  const text = {
    absent: t.iconAsk, old: t.iconOld, temp: t.iconTemp, taken: t.iconTaken(iconInfo.name),
    ready: t.iconReady(iconInfo.name) + (iconInfo.os === 'linux' ? t.iconLinux : '')
  }[s];
  // Once it is there, the reminder makes room; 更多 brings it back, with the button that takes the icon away.
  $('returnTip').hidden = !text || (s === 'ready' && !iconJust && $('moreBtn').getAttribute('aria-expanded') !== 'true');
  $('tReturn').textContent = text || '';
  $('iconBtn').hidden = !['absent', 'ready', 'old'].includes(s);
  $('iconBtn').className = s === 'absent' ? 'primary' : 'soft';
  $('iconBtn').textContent = s === 'absent' ? t.iconAdd : t.iconRemove;
}
let iconJust = false; // placed a moment ago: leave the words on the page
async function askIcon(action) {
  iconJust = action === 'add';
  const b = $('iconBtn');
  b.disabled = true;
  if (action) $('tReturn').textContent = T().iconWait;
  let fail = '';
  try {
    const r = await fetch('/api/desktop-icon', action ? { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({action}) } : {});
    if (r.ok) iconInfo = await r.json(); else fail = await r.text();
  } catch (e) { fail = e.message; }
  renderIcon();
  if (action && fail) $('tReturn').textContent = T().iconFail + fail;
  b.disabled = false;
}
$('iconBtn').onclick = () => askIcon(iconInfo.state === 'absent' ? 'add' : 'remove');
$('stopStudioBtn').onclick = async () => {
  if (!confirm(($('note').value.trim() ? T().stopDraft : '') + (iconInfo.state === 'absent' ? T().stopNoIcon : '') + T().stopConfirm)) return;
  const b = $('stopStudioBtn');
  b.disabled = true;
  const say = s => { $('msg').textContent = s; $('msg').scrollIntoView({ block: 'center' }); };
  let r;
  try {
    r = await fetch('/api/shutdown', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}' });
  } catch (_) { b.disabled = false; say(T().stopNoReply); return; }
  if (!r.ok) { b.disabled = false; say(T().stopFail + r.status + ' ' + (await r.text()).slice(0, 200)); return; }
  let j = {};
  try { j = await r.json(); } catch (_) {}
  studioStopped = true;
  applyLang();
  document.querySelectorAll('button, input, textarea, select').forEach(e => { e.disabled = true; });
  // From here on the page has one job: say how to come back. The saved text goes out of sight too.
  document.querySelectorAll('.wrap > section, .wrap > .tip, .hdr-right, #bar, #waitingMsg, #xyzTrustDock, #xyzTrustCard').forEach(e => { e.hidden = true; });
  $('stoppedCard').hidden = false;
  $('stoppedMsg').textContent = (lang === 'en' ? j.message_en : j.message_zh) || T().stopped;
  scrollTo(0, 0);
};
applyLang();
askIcon();
loadWaiting();
askAI();
askBackup();
doSearch();
initCosmos();
</script>
</body>
</html>`
