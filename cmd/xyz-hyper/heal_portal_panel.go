package main

// healPanelJS：heal 页面里「心愿与互助」面板的脚本，拼进 healingPortalHTML。
const healPanelJS = `
const $ = id => document.getElementById(id);
const say = text => { $('note').textContent = text; };
async function post(path, body, headers) {
  try { return await fetch(path, {method:'POST', headers:{'Content-Type':'application/json', ...headers}, body:JSON.stringify(body)}); }
  catch { say(tr('连不上这台电脑上的程序，这一步没有做成。')); return null; }
}

// 写下「只给自己」的愿时，这个浏览器当场拿到那一条的凭据。放本地存储，不放 cookie：cookie 会发给别的端口。
const PRIVATE_KEY = 'xyz_heal_private_v1';
let privateWish = {};
function myPrivate(){ try { return JSON.parse(localStorage.getItem(PRIVATE_KEY)) || []; } catch { return []; } }
function keepPrivate(list){ try { localStorage.setItem(PRIVATE_KEY, JSON.stringify(list)); return true; } catch { return false; } }

// 许完愿说的话，只说此刻为真的：放在哪、谁看得到、怎么再看到。
function placedNote(r, wish, pub){
  if (!pub && wish.public) return tr('这句话之前已经放进星愿海了，现在还是公开的。想只留给自己：先撤回那一条，再写一次。');
  if (!pub) {
    const token = r.headers.get('X-Warm-Self');
    const kept = token && keepPrivate([{id: wish.id, token}, ...myPrivate().filter(m => m.id !== wish.id)]);
    if (!$('panelPrivate').hidden) renderPrivate();
    return tr(kept ? '已加密存好，不会出现在星愿海里。想再看：点上面的「查看心愿与互助」，选「只给自己的愿」。' :
      '已加密存在运行程序的那台电脑上，这个浏览器里看不到。想再看，在那台电脑的终端里运行：xyz-hyper heal --list-private');
  }
  return tr('放好了，能打开这个页面的人都看得到。') + (r.headers.get('X-Warm-Return') ?
    tr('想回来看：30 天内用这个浏览器再打开 {0} （无痕窗口除外，程序要开着）。', location.origin + '/') : '');
}

function wishCard(id, text, status, extra, withdraw, mine){
  return '<div class="card">' +
    (status ? '<div class="card-meta">' + status + '</div>' : '') +
    '<div class="card-text">' + esc(text) + '</div>' + extra +
    '<div class="card-actions"><button class="btn-mini danger" data-act="' + (mine ? 'forget' : 'withdraw') + '" data-id="' + esc(id) + '" type="button">' + esc(withdraw) + '</button></div>' +
  '</div>';
}

function renderWishes(){
  const sorted = [...currentWishes].sort((a, b) => (a.fulfilled ? 1 : 0) - (b.fulfilled ? 1 : 0));
  $('wishCards').innerHTML = sorted.length ? sorted.map(w => wishCard(w.id, w.description,
    w.fulfilled ? '<span class="badge-ok">' + esc(tr('已经帮到了 · 帮忙的人：{0}', w.helper_id || tr('没留名字的人'))) + '</span>' : '<span>' + esc(tr('还在等回应')) + '</span>',
    w.fulfilled ? '' : '<div class="inline-form" style="margin-top:4px">' +
      '<input class="inline-input" data-helper-for="' + esc(w.id) + '" placeholder="' + esc(tr('谁帮到了你？写下名字')) + '" maxlength="64" style="flex:1" />' +
      '<button class="btn-mini" data-act="match" data-id="' + esc(w.id) + '" type="button">' + esc(tr('看看谁愿意帮')) + '</button>' +
      '<button class="btn-mini" data-act="confirm" data-id="' + esc(w.id) + '" type="button">' + esc(tr('确认已经帮到')) + '</button></div>',
    tr('撤回这条愿'))).join('') :
    '<div class="empty">' + esc(tr('这里还没有公开的愿。你可以在下面写一句放进来。')) + '</div>';
}

async function renderPrivate(){
  const cards = [], seen = {};
  let gone = 0;
  for (const m of myPrivate()) {
    const r = await post('/api/private', {id: m.id}, {'X-Warm-Self': m.token});
    if (!r) return;
    if (r.status === 404) { gone++; continue; }
    if (!r.ok) { $('privateCards').innerHTML = '<div class="empty">' + esc(await errText(r)) + '</div>'; return; }
    const j = await r.json();
    seen[j.id] = j;
    const status = j.public ? '<span class="warn">' + esc(tr('这句也放进过星愿海，现在能打开这个页面的人都看得到')) + '</span>' : '';
    cards.push(wishCard(j.id, j.text, status, '', tr('删掉这条'), true));
  }
  privateWish = seen;
  if (gone) cards.push('<div class="empty">' + esc(tr('另有 {0} 条现在读不到：可能已经删掉，或者程序换了数据文件夹。', gone)) + '</div>');
  $('privateCards').innerHTML = cards.join('') || '<div class="empty">' + esc(tr('这个浏览器里还没有只给自己的愿。')) + '</div>';
}

async function refresh(){
  try {
    const r = await fetch('/api/wishes');
    if (!r.ok) { say(tr(r.status === 403 ? '这个浏览器要重新登录：请用带口令的链接打开。' : '现在读不到，请稍后再试。')); return; }
    const j = await r.json();
    currentWishes = Array.isArray(j.wishes) ? j.wishes : [];
    const pubCount = j.public_count || currentWishes.length;
    stars = 180 + pubCount * 12;
    $('seaStat').textContent = tr('公开的愿 {0} 条 · 还在等回应 {1} 条', pubCount, currentWishes.filter(w => !w.fulfilled).length);
    renderWishes();
  } catch { say(tr('现在连不上这台电脑上的程序，页面上是上次看到的样子。')); }
}
refresh();
document.onvisibilitychange = () => { if (!document.hidden) refresh(); };

(async function(){
  try {
    const line = (await (await fetch('/api/wall-pulse')).json()).line;
    if (!line.endsWith('未接入')) $('wait').textContent = tr(line); // 没接上的读数不拿出来让人猜
  } catch {}
})();

// 面板夹在顶栏和许愿框中间：手机上顶栏会折成两行，按实际高度放，不盖住它们。
function placeDrawer(){
  const top = document.querySelector('.topbar').getBoundingClientRect().bottom + 8;
  drawer.style.top = top + 'px';
  drawer.style.maxHeight = Math.max(160, document.querySelector('.dock').getBoundingClientRect().top - top - 8) + 'px';
}
const drawer = $('drawer');
$('btnToggleDrawer').onclick = () => {
  const open = drawer.classList.toggle('open');
  $('btnToggleDrawer').textContent = tr(open ? '收起' : '查看心愿与互助');
  if (open) { placeDrawer(); refreshPanel(); }
};
addEventListener('resize', placeDrawer);
function refreshPanel(){ refresh(); if (!$('panelPrivate').hidden) renderPrivate(); }
$('btnRefresh').onclick = refreshPanel;
document.querySelectorAll('[data-panel]').forEach(tab => tab.onclick = () => {
  document.querySelectorAll('[data-panel]').forEach(t => {
    t.classList.toggle('active', t === tab);
    $(t.dataset.panel).hidden = t !== tab;
  });
  if (tab.dataset.panel === 'panelPrivate') renderPrivate();
});

async function removeWish(ask, body, done){
  if (!confirm(ask.join('\n\n'))) return;
  const r = await post('/api/withdraw', body);
  if (!r) return;
  if (!r.ok) { say((await errText(r)) || tr('没有撤回成功，请稍后再试。')); return; }
  if (body.all) keepPrivate(myPrivate().filter(m => m.id !== body.id));
  say(tr(done));
  refreshPanel();
}
const actions = {
  async withdraw(id){
    const w = currentWishes.find(w => w.id === id);
    const ask = [tr('要撤回这条愿吗？撤回以后找不回来。'), '「' + w.description + '」'];
    if (w.fulfilled) ask.push(tr('这条已经有人帮到过。'));
    await removeWish(ask, {id}, '已经撤回。');
  },
  async forget(id){
    const w = privateWish[id];
    const ask = [tr('要删掉这条愿吗？删掉以后找不回来。'), '「' + w.text + '」'];
    if (w.public) ask.push(tr('这句也放进过星愿海，公开的那份会一起撤回。'));
    await removeWish(ask, {id, all: true}, '已经删掉。');
  },
  async match(id){
    let r;
    try { r = await fetch('/api/match?id=' + encodeURIComponent(id)); } catch { say(tr('连不上这台电脑上的程序，这一步没有做成。')); return; }
    if (!r.ok) { say(await errText(r)); return; }
    const helpers = (await r.json()).helpers || [];
    if (!helpers.length) { say(tr('还没有人登记愿意帮忙。可以在「我能帮什么」里登记。')); return; }
    const inp = document.querySelector('[data-helper-for="' + CSS.escape(id) + '"]');
    if (inp) inp.value = helpers[0].helper_id || '';
    say(tr('有 {0} 位愿意帮忙，已经填上第一位的名字。', helpers.length));
  },
  async confirm(id){
    const helper_id = document.querySelector('[data-helper-for="' + CSS.escape(id) + '"]').value.trim();
    if (!helper_id) { say(tr('先写下是谁帮到了你，再确认。')); return; }
    const r = await post('/api/confirm', {id, helper_id});
    if (!r) return;
    if (!r.ok) { say((await errText(r)) || tr('没有确认成功，请稍后再试。')); return; }
    say(tr('记下了：这条愿有人帮到了。'));
    refresh();
  }
};
drawer.addEventListener('click', e => {
  const btn = e.target.closest('[data-act]');
  if (btn) actions[btn.dataset.act](btn.dataset.id);
});

$('panelOffer').onsubmit = async (e) => {
  e.preventDefault();
  const helper_id = $('offerHelper').value.trim(), tag = $('offerTag').value;
  const capacity = parseInt($('offerCap').value, 10) || 1;
  const out = $('offerNote');
  if (!helper_id) { out.textContent = tr('请先写下你的名字或称呼。'); return; }
  const r = await post('/api/offer', {helper_id, tag, capacity});
  if (!r) return;
  if (!r.ok) { out.textContent = (await errText(r)) || tr('没有登记成功，请稍后再试。'); return; }
  $('offerHelper').value = '';
  out.textContent = tr('登记好了，谢谢你愿意帮 {0} 次。', capacity);
};
`
