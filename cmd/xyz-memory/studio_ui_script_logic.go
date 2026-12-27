package main

const studioScriptLogic = `async function forgetMemory(id, button, noReceipt, text) {
  if (!await ask(T().forgetAsk(brief160(passages.get(id) || text)) + (text.length > 160 ? T().allOfIt(text.length) : '') + (lang === 'zh' ? '` + forgetWarning + `' : '` + forgetWarningEN + `') + (noReceipt ? T().noReceiptNote : ''), T().forgetBtn, true)) return;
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
    await doSearch(); await askDaily();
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
    if (asked() && lastMatched) $('msg').textContent += T().stillFound(asked(), lastMatched);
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

const asked = () => $('note').value.trim();
// A few characters are a search; from here on it may well be something to keep.
const sentence = s => s.length >= 8;
// Words changed in one of the small forms and not decided yet.
const halfDone = () => [...drafts.values()].some(d => d.text.trim() !== (d.start || d.box || '').trim());
const unsaved = () => asked().length >= 5;
let total = 0, searchSeq = 0, listAll = false;
let boxIsKept = false; // what the box holds is an entry already, word for word

async function doSearch() {
  const version = forgetVersion, seq = ++searchSeq, q = asked().slice(0, 200);
  let url = '/api/search?q=' + encodeURIComponent(q) + '&source=' + encodeURIComponent(activeSrc) + '&context=' + encodeURIComponent(q ? $('ctxSel').value : 60);
  if ($('dateFrom').value) url += '&from=' + encodeURIComponent($('dateFrom').value);
  if ($('dateTo').value) url += '&to=' + encodeURIComponent($('dateTo').value);
  if (aroundId) url = '/api/search?context=' + encodeURIComponent($('ctxSel').value) + '&around=' + encodeURIComponent(aroundId) + '&k=5';
  let r;
  try { r = await fetch(url); } catch (_) { lost(); return; }
  const note = $('searchNote');
  if (!r.ok) {
    if (aroundId) { aroundId = ''; return doSearch(); }
    $('found').hidden = false;
    note.textContent = await r.text(); // say it: an empty page looks like lost memories
    return;
  }
  const d = await r.json();
  if (version !== forgetVersion || seq !== searchSeq) return; // typed on meanwhile
  total = d.total;
  $('hero').hidden = $('firstRun').hidden = total > 0;
  $('found').hidden = total === 0;
  boxIsKept = (d.matches || []).some(m => m.text.trim() === asked());
  renderHead(d, q);
  renderSources(d);
  renderList(d, q);
  renderState();
}

// The line above the entries: what they are. Below it only what needs saying.
function renderHead(d, q) {
  const n = (d.matches || []).length, picked = activeSrc || $('dateFrom').value || $('dateTo').value;
  $('listHead').textContent = aroundId ? T().aroundNote : q ? (d.mixed ? T().mixed : d.matched ? T().hits(d.matched) : d.near ? T().otherWords : picked ? T().noneHere : sentence(q) ? T().newToMe : T().empty) : picked ? T().hits(d.matched || 0) : T().recent;
  const notes = [];
  if (q && !aroundId && !d.mixed && d.matched > n) notes.push(T().shown(n, d.matched));
  if (d.undated) notes.push(T().undated(d.undated));
  if (d.repeated && !q) notes.push(T().repeated(d.repeated));
  if (d.receipts_unreadable) notes.push(T().receiptsUnreadable);
  if (d.hidden_volumes) notes.push(T().hiddenCopy(d.hidden_volumes.map(h => h.volume).join(', ')));
  $('searchNote').textContent = notes.join(' ');
  if (aroundId) $('searchNote').append(button('soft', T().backBtn, () => { aroundId = ''; doSearch(); }));
  if (picked && !aroundId && !d.matched) $('searchNote').append(button('soft', T().filterOff, clearFilter));
  $('filterBtn').textContent = picked ? T().filterOn : T().filter;
}

function clearFilter() { activeSrc = ''; $('dateFrom').value = $('dateTo').value = ''; doSearch(); }
function renderSources(d) {
  const f = $('filters'); f.replaceChildren();
  const sources = Object.entries(d.by_source || {}).map(([k, v]) => [k, sourceName(k) + ' (' + v + ')']);
  if (sources.length < 2 && !activeSrc) return; // nothing to choose between
  [['', T().all + ' (' + d.total + ')'], ...sources].forEach(([k, label]) => {
    f.appendChild(button('soft' + (activeSrc === k ? ' active' : ''), label, () => { activeSrc = k; aroundId = ''; doSearch(); }));
  });
}

const FEW = 8; // entries shown when nothing was asked for
function renderList(d, q) {
  const all = d.matches || [], browsing = !q && !aroundId && !activeSrc && !$('dateFrom').value && !$('dateTo').value;
  passages.clear(); lastMatched = d.matched || 0;
  $('list').replaceChildren(...(browsing && !listAll ? all.slice(0, FEW) : all).map((m, i) => entry(m, q, i)));
  // Said in other words: behind a line once the words themselves were found, else in sight.
  if (d.near && d.sure) {
    const fold = document.createElement('details'), head = document.createElement('summary'); fold.className = 'fold';
    head.textContent = T().alsoOther; fold.append(head, ...d.near.map((m, i) => entry(m, q, all.length + i))); $('list').append(fold);
  } else if (d.near) {
    if (all.length) $('list').append(line('nearHead', T().alsoOther));
    $('list').append(...d.near.map((m, i) => entry(m, q, all.length + i)));
  }
  $('olderBtn').hidden = !browsing || listAll || all.length <= FEW;
  if (browsing && listAll && d.matched > all.length) $('searchNote').textContent = T().older(all.length);
}

// marked shows the whole text with the words that were found still marked.
function marked(text, spans) {
  const hits = [...new Set(spans.filter(s => s.h).map(s => s.t.toLowerCase()))], low = text.toLowerCase(), out = [];
  if (low.length !== text.length) return [text];
  for (let at = 0; at < text.length;) {
    const next = hits.map(h => [low.indexOf(h, at), h.length]).filter(x => x[0] >= 0).sort((a, b) => a[0] - b[0] || b[1] - a[1])[0];
    if (!next) { out.push(text.slice(at)); break; }
    if (next[0] > at) out.push(text.slice(at, next[0]));
    const mk = document.createElement('mark'); mk.textContent = text.slice(next[0], next[0] + next[1]); out.push(mk);
    at = next[0] + next[1];
  }
  return out;
}

// entry draws one memory: what was said, when and by whom. What can be done
// with it opens on request, so a page of entries is not a page of buttons.
function entry(m, q, at) {
  if (m.snippet && q) passages.set(m.id, aroundHit(m.snippet));
  const el = document.createElement('div'); el.className = 'item';
  const body = document.createElement('div'); body.className = 'item-body';
  const txt = document.createElement('div'); txt.className = 'text';
  const fill = whole => {
    txt.replaceChildren();
    if (whole || !m.snippet) { txt.append(...marked(withoutDate(m.text), m.snippet || [])); return; }
    let left = withoutDate(m.snippet.map(sp => sp.t).join('')).length; // the program's own last line is not shown
    m.snippet.map(sp => { const t = sp.t.slice(0, left); left -= t.length; return { t, h: sp.h }; }).forEach(sp => {
      if (!sp.h) { txt.append(sp.t); return; }
      const mk = document.createElement('mark'); mk.textContent = sp.t; txt.appendChild(mk);
    });
  };
  fill(false);
  const meta = document.createElement('div'); meta.className = 'meta';
  const where = document.createElement('span'); where.title = m.volume;
  where.textContent = [when(m.time), m.role === 'note' ? (m.title ? '' : T().who.note) : (T().who[m.role] || m.role) + ' · ' + sourceName(m.source),
    m.title ? '《' + m.title + '》' : '', m.self ? T().thisOne : '',
    m.confirmed && !m.later ? T().confirmed(when(m.confirmed + 'T12:00:00').replace(/ \d\d:\d\d$/, '')) : ''].filter(Boolean).join(' · ');
  if (m.self) { el.classList.add('self'); el.setAttribute('aria-current', 'true'); }
  meta.append(where);
  if (m.cut) {
    let whole = false;
    const more = document.createElement('button'); more.type = 'button'; more.className = 'quiet text-more';
    more.textContent = T().showFull;
    more.onclick = () => { whole = !whole; fill(whole); more.textContent = whole ? T().showSnippet : T().showFull; };
    meta.append(more);
  }
  const acts = document.createElement('button');
  acts.type = 'button'; acts.className = 'quiet acts'; acts.textContent = '⋯';
  acts.setAttribute('aria-label', T().actsOf(brief(m.text))); acts.setAttribute('aria-expanded', 'false');
  const row = document.createElement('div'); row.className = 'do'; row.hidden = true;
  let filled = false;
  acts.onclick = () => {
    if (!filled) fillActs(m, row);
    filled = true;
    row.hidden = !row.hidden; acts.setAttribute('aria-expanded', String(!row.hidden));
  };
  body.append(txt, meta);
  markUpdate(m, el, body, meta, row, at < 3 ? q : '');
  meta.append(acts);
  body.append(row); el.append(body);
  if (selected.has(m.id)) acts.onclick();
  return el;
}

function fillActs(m, row) {
  const near = button('soft around', T().aroundBtn, () => { aroundId = m.id; doSearch(); });
  near.setAttribute('aria-label', T().aroundOne(brief(m.text)));
  const cb = document.createElement('input'); cb.type = 'checkbox'; cb.checked = selected.has(m.id);
  cb.setAttribute('aria-label', T().pick(brief(m.text)));
  cb.onchange = () => { if (cb.checked) selected.add(m.id); else selected.delete(m.id); updateBar(); };
  const pickLabel = document.createElement('label'); pickLabel.append(cb, ' ' + T().pickShort);
  const forget = document.createElement('button');
  forget.type = 'button'; forget.className = 'soft forget';
  forget.textContent = T().forgetBtn;
  forget.setAttribute('aria-label', T().forgetOne(brief(m.text)));
  const omit = document.createElement('input'); omit.type = 'checkbox';
  const label = document.createElement('label');
  label.append(omit, ' ' + (lang === 'zh' ? '不留回执' : 'No receipt'));
  forget.onclick = () => forgetMemory(m.id, forget, omit.checked, m.text);
  row.append(near, forget, label, pickLabel);
}

// A day this week needs no year, and today no date.
function when(time) {
  if (!time) return T().timeUnknown;
  const t = new Date(time), now = new Date(), loc = lang === 'zh' ? 'zh-CN' : 'en-GB';
  const clock = t.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit' });
  if (t.toDateString() === now.toDateString()) return T().today + ' ' + clock;
  return t.toLocaleDateString(loc, t.getFullYear() === now.getFullYear() ? { month: 'long', day: 'numeric' } : { year: 'numeric', month: 'long', day: 'numeric' });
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

// The box. Typing looks for what was said before; the button keeps the words.
let typing = 0;
function growBox() { const n = $('note'); n.style.height = 'auto'; n.style.height = n.scrollHeight + 'px'; }
// takeOut removes what was kept from the box, and leaves what was typed since.
function takeOut(kept) {
  const n = $('note');
  if (n.value.startsWith(kept)) n.value = n.value.slice(kept.length).replace(/^\s+/, '');
  growBox();
}
function lookNow() { clearTimeout(typing); aroundId = ''; listAll = false; return doSearch(); }
function saveBox() {
  if (!$('note').value.trim()) { $('msg').textContent = T().emptyNote; $('note').focus(); return; }
  importPayload('note.md', $('note').value, '', true);
}
$('note').oninput = () => { growBox(); $('msg').textContent = ''; clearTimeout(typing); typing = setTimeout(lookNow, 180); };
$('note').onkeydown = async e => {
  if (e.key !== 'Enter' || e.shiftKey || e.isComposing || e.keyCode === 229) return; // 229: choosing a word in an input method
  e.preventDefault();
  if (e.metaKey || e.ctrlKey) { saveBox(); return; }
  await lookNow();
  if (asked() && !boxIsKept) $('msg').textContent = T().notKeptYet; // in a chat Enter sends; here it only looks
};
$('saveBtn').onclick = saveBox;
$('sampleBtn').onclick = () => { if (!asked()) $('note').value = T().sampleText; growBox(); $('note').focus(); };
$('olderBtn').onclick = () => { listAll = true; doSearch(); };
$('filterBtn').onclick = () => { const open = $('searchOpts').hidden; $('searchOpts').hidden = !open; $('filterBtn').setAttribute('aria-expanded', String(open)); };
['dateFrom', 'dateTo', 'ctxSel'].forEach(id => { $(id).onchange = () => {
  const a = $('dateFrom'), b = $('dateTo');
  if (a.value && b.value && a.value > b.value) [a.value, b.value] = [b.value, a.value]; // picked the other way round
  doSearch();
}; });
$('drop').onclick = () => $('file').click();
$('file').onchange = e => { const picked = Array.from(e.target.files); e.target.value = ''; importFiles(picked); };
// A file may be let go anywhere on the page.
const carriesFiles = e => !studioStopped && Array.from(e.dataTransfer.types).includes('Files');
document.ondragover = e => { if (!carriesFiles(e)) return; e.preventDefault(); $('dropHint').hidden = false; };
document.ondragleave = e => { if (!e.relatedTarget) $('dropHint').hidden = true; };
document.ondrop = e => { $('dropHint').hidden = true; if (!carriesFiles(e)) return; e.preventDefault(); showSettings(false, true); importFiles(e.dataTransfer.files); };
// Leaving with a sentence in the box that is kept nowhere: the browser asks first.
window.onbeforeunload = e => { if (!studioStopped && ((unsaved() && !boxIsKept) || halfDone())) e.preventDefault(); };
$('langBtn').onclick = () => { lang = lang === 'zh' ? 'en' : 'zh'; try { localStorage.setItem('xyz_lang', lang); } catch {} $('msg').textContent = ''; applyLang(); doSearch(); growBox(); initCosmos(); };
$('clearBtn').onclick = () => { selected.clear(); updateBar(); doSearch(); };
$('copyBtn').onclick = () => copyEndpoint('/api/excerpt', '已复制。发给别人之前，请自己再看一遍。', 'Copied. Read it over yourself before sending it to anyone.');
$('wisdomBtn').onclick = () => copyEndpoint('/api/wisdom-capsule', '已复制。会尽量遮掉邮箱、路径、电话、密钥，发出去之前请自己再看一遍。', 'Copied. Emails, paths, phone numbers and keys are masked where found; read it over before sending.');
$('failedBtn').onclick = () => copyEndpoint('/api/failed-lesson', '已复制避坑摘要（带证伪模板）。发出去之前请自己再看一遍。', 'Copied pitfall summary (with a falsification template). Read it over before sending.');
$('experienceBtn').onclick = () => copyEndpoint('/api/experience-card', '已复制经验卡。只遮掉了邮箱、路径、电话、证件和卡号、密码和密钥这几类；人名、地址等认不出来，原句那一列留空。发出去之前请自己逐字看一遍。', 'Copied the experience card. Only emails, paths, phone numbers, ID and card numbers, passwords and keys are masked; names and addresses are not recognised, and the quote column is left empty. Read every word before sending it.');

$('genSharesBtn').onclick = async () => {
  const r = await fetch('/api/key/split', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}' });
  if (!r.ok) { $('sharesMsg').textContent = await r.text(); return; }
  const d = await r.json(); const box = $('sharesOut'); box.replaceChildren();
  (d.shares || []).forEach((s, i) => { const el = document.createElement('div'); el.className = 'item'; el.tabIndex = 0; el.textContent = 'Share #' + (i + 1) + ': ' + s; box.appendChild(el); });
  $('checkRow').hidden = false;
  $('sharesMsg').textContent = lang === 'zh' ? '这是钥匙的 3 份备份：钥匙丢了，任意 2 份能找回来，只有 1 份不行。这一套 3 份要一起用，别和以前抄的混：不是同一套拼不回来。\n' + d.guide_zh : 'These are 3 backup shares of your key: any 2 bring a lost key back; 1 alone cannot. Use these 3 as a set; shares from different sets do not fit together.\n' + d.guide_en;
};
$('verifySharesBtn').onclick = async () => {
  const r = await fetch('/api/key/verify-recovery', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({share_a: $('vA').value, share_b: $('vB').value}) });
  if (!r.ok) { $('sharesMsg').textContent = (lang === 'zh' ? '校验失败：' : 'Verify failed: ') + await r.text(); return; }
  const d = await r.json();
  $('sharesMsg').textContent = d.matched ? (lang === 'zh' ? '抄对了：这两份能恢复出现在用的钥匙。把纸分开放好。' : 'Written down right: these 2 shares recover your current key. Keep the sheets apart.') : (lang === 'zh' ? '不匹配：恢复出的密钥与当前库不一致' : 'Mismatch: recovered key does not match current vault.');
  if (!d.matched) return;
  $('sharesOut').replaceChildren(); $('vA').value = $('vB').value = ''; $('checkRow').hidden = true;
  await askBackup();
  $('backupMsg').textContent = $('backupMsg').textContent.replace(B().next, ''); // that step is done now
};
applyLang();
askIcon();
loadWaiting();
askAI();
askBackup();
askDaily();
doSearch();
initCosmos();
$('note').focus();
</script>
</body>
</html>`
