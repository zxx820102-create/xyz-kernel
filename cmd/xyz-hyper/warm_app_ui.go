package main

// 页面上的话都是候选措辞，待主人定。英文在 warm_app_en.go。
const warmHumanAppHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<link rel="manifest" href="/manifest.json" />
<meta name="theme-color" content="#9a6414" />
<title>XYZ · 许愿与互助</title>
<style>
  :root { --bg:#fbf7f0; --card:#ffffff; --ink:#2d241c; --muted:#7c6d5f; --gold:#9a6414; --gold-soft:#f8eedb; --sage:#2f7a58; --sage-soft:#e7f4ed; --line:#ece3d5; }
  * { box-sizing:border-box; margin:0; padding:0; }
  html { -webkit-text-size-adjust:100%; max-width:100%; }
  body { background:radial-gradient(circle at 50% 0%, #fffaf0 0%, var(--bg) 65%); color:var(--ink); font-family:"PingFang SC",-apple-system,BlinkMacSystemFont,sans-serif; min-height:100vh; padding:28px 18px 64px; max-width:100%; overflow-wrap:anywhere; }
  .wrap { max-width:740px; width:100%; margin:0 auto; }
  .hero { text-align:center; margin-bottom:24px; position:relative; }
  #langBtn { position:absolute; top:0; right:0; background:none; border:none; color:var(--muted); min-height:44px; padding:0 8px; font-size:13px; cursor:pointer; }
  .halo { width:60px; height:60px; margin:0 auto 10px; border-radius:50%; background:radial-gradient(circle, #f6d38b 0%, rgba(246,211,139,0.22) 60%, transparent 72%); animation:breathe 16.18s ease-in-out infinite; }
  @keyframes breathe { 0%,100%{transform:scale(0.92);opacity:.78;} 38%{transform:scale(1.12);opacity:1;} }
  h1 { font-size:24px; font-weight:600; letter-spacing:0.04em; margin-bottom:8px; }
  .warmth { display:inline-flex; gap:10px; align-items:center; justify-content:center; background:var(--gold-soft); color:#7a4f0d; padding:6px 16px; border-radius:999px; font-size:13px; max-width:100%; }
  .nav { display:flex; justify-content:center; gap:8px; margin-bottom:20px; flex-wrap:wrap; }
  .tab { background:#fff; border:1px solid var(--line); color:var(--muted); padding:7px 16px; min-height:44px; border-radius:999px; font-size:14px; cursor:pointer; max-width:100%; }
  .tab.active { background:var(--gold); color:#fff; border-color:var(--gold); }
  .panel { display:none; } .panel.active { display:block; }
  .card { max-width:100%; min-width:0; background:var(--card); border:1px solid var(--line); border-radius:20px; padding:20px; box-shadow:0 8px 28px rgba(80,58,32,0.04); margin-bottom:16px; }
  textarea, input[type=text], input[type=number] { width:100%; max-width:100%; min-width:0; min-height:44px; border:1px solid var(--line); border-radius:14px; padding:11px 14px; font-size:14px; color:var(--ink); background:#fffdf9; outline:none; font-family:inherit; }
  textarea { min-height:76px; resize:vertical; line-height:1.6; }
  .row > input[type=text], .row > input[type=number] { flex:1 1 140px; }
  .row { display:flex; gap:10px; align-items:center; justify-content:space-between; margin-top:10px; flex-wrap:wrap; }
  button.primary { background:var(--gold); color:#fff; border:none; border-radius:999px; padding:8px 20px; min-height:44px; font-size:14px; font-weight:500; cursor:pointer; max-width:100%; }
  button.soft { background:var(--sage-soft); color:var(--sage); border:1px solid rgba(47,122,88,0.22); border-radius:999px; padding:6px 14px; min-height:44px; font-size:13px; cursor:pointer; max-width:100%; }
  .item { max-width:100%; min-width:0; background:var(--card); border:1px solid var(--line); border-radius:16px; padding:16px 18px; margin-bottom:12px; }
  .item-body { font-size:15px; line-height:1.65; margin-bottom:10px; }
  .meta { font-size:12px; color:var(--muted); display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px; }
  .badge { background:var(--sage-soft); color:var(--sage); padding:3px 10px; border-radius:999px; font-size:12px; }
  .offer-box { margin-top:8px; padding:10px 12px; background:#fffaf0; border-radius:10px; font-size:13px; color:#7a551c; }
  .status { font-size:15px; font-weight:600; color:var(--sage); margin-bottom:8px; }
  .waiting .status { color:var(--muted); }
  #myWishes .offer-box { font-size:15px; line-height:1.65; }
  .link-btn { display:inline-flex; align-items:center; color:var(--gold); text-decoration:none; border:1px solid rgba(154,100,20,0.45); padding:6px 14px; min-height:44px; border-radius:999px; font-size:13px; max-width:100%; }
  .check { font-size:13px; color:var(--muted); display:flex; align-items:center; gap:6px; min-height:44px; }
  .check input { width:20px; height:20px; }
  @media (max-width:420px) { body { padding:20px 12px 48px; } h1 { font-size:21px; } .card { padding:16px; } .row > * { max-width:100%; } }
</style>
</head>
<body>
<div class="wrap">
  <div class="hero">
    <button id="langBtn" type="button" onclick="switchLang()">English</button>
    <div class="halo"></div>
    <h1>愿每一份善意都被看见</h1>
    <div class="warmth" id="warmthBadge">正在读取…</div>
  </div>

  <div class="nav">
    <button class="tab active" onclick="showTab('wishes',this)">许愿和回应</button>
    <button class="tab" onclick="showTab('bounties',this)">请人帮忙</button>
    <button class="tab" onclick="showTab('guild',this)">一起做的事</button>
    <button class="tab" onclick="showTab('dm',this)">悄悄话（演示）</button>
  </div>

  <div id="tab-wishes" class="panel active">
    <div id="wishPlaced" role="status"></div>
    <div id="myWishes"></div>
    <div class="card">
      <textarea id="wishText" data-draft placeholder="写下此刻的心愿、一个小需要，或一句送给陌生人的温暖…"></textarea>
      <div class="row">
        <input type="text" id="authorName" style="width:170px;max-width:100%" placeholder="你的称呼（可选）" />
        <button class="primary" onclick="postWish()">放进星愿海</button>
      </div>
    </div>
    <div id="wishList"></div>
  </div>

  <div id="tab-bounties" class="panel">
    <div class="card">
      <div class="meta" style="margin-bottom:10px;"><span>写下一件想请人帮忙的事，答谢先从你的积分里扣下。只存在这台电脑上；现在还不能结清，也不会自动退回。</span><span id="myCredits" class="badge">我的可用积分：读取中…</span><span id="myTimebank" class="badge">我帮人得到的互助积分：读取中…</span></div>
      <div class="row">
        <input type="text" id="btTitle" style="flex:1 1 220px" placeholder="想请人帮忙做什么？" />
        <input type="number" id="btAmt" min="0.0001" step="0.0001" style="width:90px;max-width:100%" value="15" aria-label="答谢多少积分" />
        <button class="primary" onclick="postBounty()">发布并扣下积分</button>
      </div>
    </div>
    <div id="bountyList"></div>
  </div>

  <div id="tab-guild" class="panel">
    <div class="card">
      <h3 style="font-size:16px;margin-bottom:8px;">一起做的事</h3>
      <div class="meta">人和 AI 一起做，做完由没参与的人检查一遍。</div>
      <div class="meta" id="guildTitle"></div>
    </div>
    <div id="guildTasks"></div>
  </div>

  <div id="tab-dm" class="panel">
    <div class="card">
      <div class="meta" style="margin-bottom:8px;">本机演示：还没有接通真正的对方。消息不会离开这台电脑，重启后清空。勾上「看过就删」，读一次就没了。</div>
      <div class="row">
        <input type="text" id="dmText" style="flex:1 1 220px" placeholder="写一句悄悄话…" />
        <label class="check"><input type="checkbox" id="dmBurn" checked /> 看过就删</label>
        <button class="primary" onclick="sendDM()">发送</button>
      </div>
      <div id="dmPreview" style="margin-top:10px;font-size:13px;color:var(--sage);"></div>
    </div>
    <div id="dmList"></div>
  </div>

  <div class="card" style="margin-top:20px;">
    <div class="meta">
      <span>东西都存在这台电脑上。用浏览器菜单里的「添加到主屏幕」，可以像 App 一样打开。</span>
      <a class="link-btn" href="/api/export.xyz">下载一份备份（.xyz）</a>
    </div>
    <div class="row" id="peerRow" style="display:none">
      <input type="text" id="peerUrl" style="flex:1 1 220px" placeholder="好友那台电脑的地址，例如 http://127.0.0.1:8789" />
      <button class="soft" onclick="syncPeer()">和这台电脑同步</button>
    </div>
  </div>
</div>
<script>` + warmAppEN + uiLangJS + `
function showTab(name, btn) {
  document.querySelectorAll('.panel').forEach(p => p.classList.remove('active'));
  document.querySelectorAll('.tab').forEach(b => b.classList.remove('active'));
  document.getElementById('tab-' + name).classList.add('active');
  btn.classList.add('active');
}
function part(parent, tag, style, label, onClick) {
  const child = document.createElement(tag);
  child.className = style;
  child.textContent = label;
  if (onClick) child.onclick = onClick;
  parent.appendChild(child);
  return child;
}
const onDevice = ['localhost', '127.0.0.1', '[::1]'].includes(location.hostname);
let nodeId = '';
function stored(key) {
  try { return onDevice && localStorage.getItem(key); } catch { return null; }
}
function selfControls(el, w, token) {
  const key = 'warm-note:' + w.id;
  const saved = stored(key);
  if (!saved && w.status !== 'open') return;
  const row = part(el, 'div', 'row', '');
  const feedback = part(row, 'span', 'meta', tr(saved ? '只留在这个浏览器里' : '给 24 小时后的自己 · 只存在这个浏览器里'));
  feedback.setAttribute('aria-live','polite');
  part(row, 'button', 'soft', tr(saved ? '读读我留的话' : '给自己留一句'), async () => {
    const text = saved ? '' : prompt(tr('等明天再回到这里，你想读到自己写下的哪句话？'));
    if (!saved && (!text || !text.trim())) return;
    try {
      const r = await fetch('/api/self', {method:'POST', redirect:'error',
        headers:{'Content-Type':'application/json','X-Warm-Self':token},
        body:JSON.stringify({wish_id:w.id, text, sealed:saved})});
      if (!r.ok) { feedback.textContent = await errText(r); return; }
      const note = await r.json();
      if (note.sealed) {
        localStorage.setItem(key, note.sealed);
        row.remove();
        selfControls(el, w, token);
        return;
      }
      feedback.textContent = note.text ? tr('你留给自己的话：{0}', note.text) :
        tr('到 {0} 再来读吧', new Date(note.ready_at).toLocaleString());
    } catch { feedback.textContent = tr('这次没能存取，请检查本机连接和浏览器存储。'); }
  });
}
function say(title, ...lines) {
  const box = document.getElementById('wishPlaced'); box.replaceChildren();
  const el = part(box, 'div', 'card', '');
  part(el, 'div', 'status', title);
  lines.forEach(line => part(el, 'div', 'item-body', line));
  el.scrollIntoView({block:'start'});
}
// 只说此刻为真的话：谁看得到、怎么回来。
function sayPlaced(comesBack) {
  say(tr('放好了'), tr('目前只有能打开这台电脑链接的人看得到，包括用这个浏览器的人。'), comesBack ?
    tr('想回来看有没有人回应：30 天内用这个浏览器再打开 {0} （无痕窗口除外）。程序关掉过的话，先像这次一样把它开起来。', location.origin + '/') :
    tr('想回来看有没有人回应：请留好这次打开用的那条带口令的链接。'));
}
// 愿在朋友那台电脑上的，要等下次同步才到，不能说「已送到」。
function sayAnswered(w) {
  if (w.author_id === nodeId) say(tr('已送到'), tr('等许愿的人来看。对方下次打开这个页面，就会看到你这句话。'));
  else say(tr('写下了'), tr('这条愿在朋友那台电脑上，下次同步以后，对方才看得到你这句话。'));
}
function renderWishes(d) {
  const wl = document.getElementById('wishList'); wl.replaceChildren();
  const mine = document.getElementById('myWishes'); mine.replaceChildren();
  const wishes = d.wishes || [];
  const real = new Set(d.real_help_ids || []), demo = new Set(d.demo_wish_ids || []);
  const source = wishes.find(w => w.author_id === d.node_id && w.status === 'confirmed' &&
    w.receipt_id && !w.passed_to && stored('warm-owner:' + w.id));
  if (wishes.length === 0) {
    // 还没有任何愿：只在页面上画两条示例，不写进库、不同步、不计数，也不能点。
    [['远方的朋友', '最近连续加班有点累，希望能收到一句温暖的鼓励。'],
     ['小林', '正在给家里的老人整理一份手机防诈骗图文指南，欢迎补充一条建议。']].forEach(x => {
      const el = part(wl, 'div', 'item', '');
      part(el, 'div', 'item-body', tr(x[1]));
      const row = part(el, 'div', 'meta', tr('来自 {0}', tr(x[0])));
      part(row, 'span', 'badge', tr('示例 · 这不是真人的愿'));
    });
    return;
  }
  wishes.forEach(w => {
    const own = w.author_id === d.node_id;
    const token = own && stored('warm-owner:' + w.id);
    // 自己还没了结的愿放在最上面，有回应的排在前头；状态只照本机存的写，不猜、不凑数。
    const top = token && w.status !== 'confirmed', replied = w.status === 'offered';
    const el = part(top ? mine : wl, 'div', top && !replied ? 'item waiting' : 'item', '');
    if (top) {
      part(el, 'div', 'status', tr(replied ? '有人回应了你的愿' : '你的愿还没有人回应'));
      if (replied) mine.insertBefore(el, mine.querySelector('.waiting'));
    }
    part(el, 'div', 'item-body', w.text);
    if (w.status !== 'offered' && w.offer_message) part(el, 'div', 'offer-box', tr('来自 {0} 的回应：{1}', w.offer_name, w.offer_message));
    if (w.status === 'confirmed' && w.gratitude_note) part(el, 'div', 'offer-box', tr('许愿人的回信：{0}', w.gratitude_note));
    // 没填称呼的愿存的是「我」，别人看到「来自 我」会以为是自己写的。
    const named = w.author_name && w.author_name !== '我';
    const row = part(el, 'div', 'meta', tr('来自 {0}', named ? w.author_name : tr(token ? '我' : '没留名字的人')));
    row.style.marginTop = '10px';
    if (demo.has(w.id)) {
      part(row, 'span', 'badge', tr('示例 · 这不是真人的愿'));
      return;
    }
    if (w.status === 'confirmed') {
      part(row, 'span', 'badge', real.has(w.id) ?
        tr('许愿的人确认收到了 · {0} 得到 1.0 个互助积分', w.helper_name) :
        tr('已确认收到 · 没有计积分（在同一台电脑上回应的，或是旧记录）'));
    } else if (w.status === 'offered') {
      const offers = [w, ...(w.other_offers || [])];
      if (!token && own) part(row, 'span', 'meta', tr('已送到，等许愿的人用许愿时的那个浏览器来看'));
      if (token && offers.length > 1) part(el, 'p', 'meta', tr('请选择你实际收到的帮助。只能确认一份，也可以先不选。'));
      if (offers.length === 8) part(el, 'p', 'meta', tr('已达到同时保留的回应上限，可能还有未列出的回应。'));
      offers.forEach(o => {
        const who = (o.offer_name || tr('一位同行者')) + (offers.length > 1 ? ' · ' + o.offer_by : '');
        const box = part(el, 'div', 'offer-box', tr('来自 {0} 的回应：{1}', who, o.offer_message || ''));
        if (token) part(part(box, 'div', 'row', ''), 'button', 'primary', tr('收到帮助 · 写一句回信'), () => confirmCare(w.id, o));
      });
    } else if (!token) {
      part(row, 'button', 'soft', tr('我来伸手帮一把'), () => offerHelp(w.id));
      if (source && !own) part(row, 'button', 'soft', tr('把收到的心传下去'), () => offerHelp(w.id, source));
    }
    if (token) selfControls(el,w,token);
  });
}
async function refresh() {
  let d;
  try {
    const r = await fetch('/api/state');
    if (!r.ok) throw r;
    d = await r.json();
  } catch (e) {
    document.getElementById('warmthBadge').textContent = tr(e.status === 403 ?
      '这个浏览器要重新登录：请用带口令的链接打开。下面是上次看到的样子' :
      '现在连不上这台电脑上的程序，下面是上次看到的样子');
    return;
  }
  nodeId = d.node_id;
  document.getElementById('warmthBadge').textContent = tr(d.warmth_text);
  document.getElementById('myCredits').textContent = tr(d.my_credits_text);
  document.getElementById('myTimebank').textContent = tr(d.my_timebank_text);
  document.getElementById('peerRow').style.display = d.sync_ready ? '' : 'none';

  renderWishes(d);

  const demoTitle = title => (d.demo_titles || []).includes(title);
  const bl = document.getElementById('bountyList'); bl.replaceChildren();
  (d.bounties || []).forEach(b => {
    const el = part(bl, 'div', 'item', '');
    part(el, 'div', 'item-body', demoTitle(b.title) ? tr(b.title) : b.title);
    const meta = part(el, 'div', 'meta', '');
    part(meta, 'span', 'badge', tr('答谢 {0} 积分（已扣下）', b.escrow_amount));
    if (demoTitle(b.title)) part(meta, 'span', 'badge', tr('示例'));
    part(meta, 'span', '', tr({open:'还没结清', settled:'已结清', refunded:'已退回'}[b.status] || b.status));
  });

  document.getElementById('guildTitle').textContent = tr('主题：{0}', tr(d.guild_topic || ''));
  const gl = document.getElementById('guildTasks'); gl.replaceChildren();
  (d.guild_tasks || []).forEach(t => {
    const demo = demoTitle(t.title), el = part(gl, 'div', 'item', '');
    part(el, 'div', 'item-body', demo ? tr(t.title) : t.title);
    const meta = part(el, 'div', 'meta', '');
    if (demo) part(meta, 'span', 'badge', tr('示例'));
    part(meta, 'span', '', tr('谁在做：{0} · 怎样算不成立：{1}', demo ? tr(t.owner_id) : t.owner_id, demo ? tr(t.falsifier) : t.falsifier));
    if (t.completed) part(meta, 'span', 'badge', tr('已由别人检查过'));
    else part(meta, 'button', 'soft', tr('我检查过了，没问题'), () => verifyTask(t.task_id));
  });

  const dl = document.getElementById('dmList'); dl.replaceChildren();
  (d.dm_messages || []).forEach(m => {
    const meta = part(part(dl, 'div', 'item', ''), 'div', 'meta', '');
    part(meta, 'span', '', tr('一句悄悄话（{0}写的）', tr(m.sender)));
    if (m.retracted) part(meta, 'span', 'badge', tr('已删除'));
    else part(meta, 'button', 'soft', tr(m.burn ? '打开看（看过就删）' : '打开看'), () => readDM(m.id, m.burn));
  });
}
async function postWish() {
  const text = document.getElementById('wishText').value.trim(); if (!text) return;
  const author = document.getElementById('authorName').value.trim() || '我';
  let r;
  try { r = await fetch('/api/wish', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({author, text})}); }
  catch { alert(tr('连不上这台电脑上的程序，没能确认这条愿放好。你写的字还在，等程序开起来再点一次。')); return; }
  if (!r.ok) { alert(await errText(r)); return; }
  const w = await r.json(), token = r.headers.get('X-Warm-Self');
  if (onDevice && token) {
    try { localStorage.setItem('warm-owner:' + w.id, token); }
    catch { alert(tr('愿已写下。浏览器存储不可用，暂时不能给自己留话。')); }
  }
  document.getElementById('wishText').value = '';
  await refresh();
  sayPlaced(onDevice && r.headers.get('X-Warm-Return'));
}
async function offerHelp(id, source) {
  const msg = prompt(source ? tr('把「{0}」收到的心传给这份愿，想说点什么？', source.text) : tr('写一句你愿意提供的具体帮助或温暖：'), tr('我来帮你一起搞定这件事！'));
  if (!msg) return;
  const helper = (prompt(tr('你的称呼（可以留空）')) || '').trim();
  const headers = {'Content-Type':'application/json'};
  if (source) headers['X-Warm-Self'] = stored('warm-owner:' + source.id);
  const r = await fetch('/api/offer', {method:'POST', redirect:'error', headers, body:JSON.stringify({wish_id:id, helper, message:msg, source:source && source.id})});
  if (!r.ok) { alert(await errText(r)); return; }
  const w = await r.json();
  await refresh();
  sayAnswered(w);
}
async function confirmCare(id, o) {
  const choice = {offer_by:o.offer_by, offer_name:o.offer_name, offer_message:o.offer_message};
  const note = prompt(tr('确认收到了「{0}」的帮助？可以写一句回信，也可以取消。', o.offer_name || tr('一位同行者')));
  if (note === null) return;
  const r = await fetch('/api/confirm', {method:'POST', redirect:'error',
    headers:{'Content-Type':'application/json','X-Warm-Self':stored('warm-owner:' + id) || ''},
    body:JSON.stringify({wish_id:id, gratitude:note.trim(), choice})});
  if (!r.ok) { alert(await errText(r)); if (r.status === 409) refresh(); return; }
  refresh();
}
async function postBounty() {
  const title = document.getElementById('btTitle').value.trim(); const amount = parseFloat(document.getElementById('btAmt').value);
  if (!title || !(amount > 0) || !document.getElementById('btAmt').checkValidity()) { alert(tr('请写下要帮的事和正数积分，最多保留四位小数。')); return; }
  const result = await fetch('/api/bounty/post', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({title, amount})});
  if (!result.ok) { alert(await errText(result)); return; }
  document.getElementById('btTitle').value = ''; refresh();
}
async function verifyTask(id) {
  await fetch('/api/guild/verify', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({task_id:id})});
  refresh();
}
async function sendDM() {
  const text = document.getElementById('dmText').value.trim(); if (!text) return;
  const burn = document.getElementById('dmBurn').checked;
  await fetch('/api/dm/send', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({text, burn})});
  document.getElementById('dmText').value = ''; refresh();
}
async function readDM(id, burn) {
  const r = await fetch('/api/dm/read?id=' + id, {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'});
  const p = document.getElementById('dmPreview');
  if (r.ok) { const d = await r.json(); p.textContent = tr(burn ? '内容：{0}（这条已经删掉了）' : '内容：{0}', d.plaintext); }
  else { p.textContent = await errText(r); }
  refresh();
}
async function syncPeer() {
  const u = document.getElementById('peerUrl').value.trim(); if (!u) return;
  const r = await fetch('/api/sync-peer', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify({peer_url:u})});
  document.getElementById('peerUrl').value = '';
  if (!r.ok) { alert(await errText(r)); return; }
  refresh();
}
// 页面开着过了夜，切回来也要看到此刻的状态。
document.onvisibilitychange = () => { if (!document.hidden) refresh(); };
refresh();
</script>
</body>
</html>`
