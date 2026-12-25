package main

// The card of sentences an AI handed over, and the "changed my mind" form under a
// search result. Candidate wording (候选措辞).
const studioWaitingCard = `<section class="card" id="waitingCard" aria-labelledby="tWaiting" hidden>
    <strong id="tWaiting">AI 想请你记下这些话</strong>
    <div class="sub" id="tWaitingSub"></div>
    <div class="list" id="waitingList"></div>
  </section>
  <div class="msg" id="waitingMsg" role="status" aria-live="polite" hidden></div>
  <div class="tip" id="aiTip" hidden>
    <span id="tAI" role="status" aria-live="polite" style="flex:1;min-width:200px"></span>
    <button class="soft" id="aiPauseBtn">暂停 AI 读取</button>
  </div>
`

const studioScriptUpdates = `const UPDATES = {
  zh: {
    title: n => 'AI 想请你记下 ' + n + ' 句',
    sub: '你点「存下」才会进你的记忆，点「不要」就删掉。字可以改。',
    was: '它取代了这条（不对就取消勾选）：', maybe: '它是不是取代了下面哪条？是就勾上，以后搜到旧的会先看到新的。',
    keep: '存下', no: '不要', cancel: '算了',
    kept: '记下了。以后搜到旧的那条，会先看到这一句。', keptNew: '记下了。',
    dropped: '好，没有存。',
    label: '要记下的这一句', fail: '没存成：',
    change: '改主意了', start: s => '原来：' + s + '。现在：', unfinished: '请把现在的说法写完，再点「存下」。',
    later: '后来改了，现在算数的是：', now: '现在算数',
    aiToday: (n, t) => 'AI 今天从这里查到过 ' + n + ' 次' + (t ? '，最近一次来是 ' + t : '') + '。只记次数，不记内容。',
    aiPaused: '已暂停：AI 现在读不到这里，也不能递话过来。', aiUnusable: 'AI 来访的记录读不出来，不知道查过几次。',
    aiPause: '暂停 AI 读取', aiResume: '恢复 AI 读取', aiFail: '没改成：',
    retold: s => ' 还有一条改主意的话里也写着它：「' + s + '」。想一起忘掉，搜到它再点「忘记」。'
  },
  en: {
    title: n => 'Your AI asks you to keep ' + n + (n === 1 ? ' sentence' : ' sentences'),
    sub: 'Nothing enters your memory until you press Keep. No deletes it. You can edit the words.',
    was: 'It replaces this one (untick if wrong):', maybe: 'Does it replace one of these? Tick it, and a search that finds the old one will show the new one first.',
    keep: 'Keep', no: 'No', cancel: 'Never mind',
    kept: 'Kept. A search that finds the old entry now shows this one first.', keptNew: 'Kept.',
    dropped: 'OK, not saved.',
    label: 'The sentence to keep', fail: 'Not saved: ',
    change: 'I changed my mind', start: s => 'Before: ' + s + '. Now: ', unfinished: 'Please finish what it is now, then press Keep.',
    later: 'Changed later. What counts now: ', now: 'counts now',
    aiToday: (n, t) => 'AI found something here ' + n + (n === 1 ? ' time' : ' times') + ' today' + (t ? '; its last visit was ' + t : '') + '. Only the count is kept, never the content.',
    aiPaused: 'Paused: no AI can read here or hand anything over now.', aiUnusable: 'The record of AI visits cannot be read, so the count is unknown.',
    aiPause: 'Pause AI access', aiResume: 'Let AI read again', aiFail: 'Not changed: ',
    retold: s => ' A later change still mentions it: "' + s + '". To forget that too, find it and press Forget.'
  }
};
const U = () => UPDATES[lang];
let waiting = [], waitingShown = '';

function button(cls, text, onclick) {
  const b = document.createElement('button'); b.type = 'button'; b.className = cls; b.textContent = text; b.onclick = onclick;
  return b;
}
function line(cls, text) { const d = document.createElement('div'); d.className = cls; d.textContent = text; return d; }
function sayWaiting(text) { $('waitingMsg').hidden = !text; $('waitingMsg').textContent = text; }

async function decide(body, done) {
  if (body.action === 'save' && !betaAck) { sayWaiting(T().betaFirst); $('betaAckBtn').focus(); return; }
  let r;
  try { r = await fetch('/api/proposals', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body) }); }
  catch (e) { sayWaiting(U().fail + e.message); return; }
  if (!r.ok) { sayWaiting(U().fail + await r.text()); if (r.status === 409) loadWaiting(); return; }
  sayWaiting(done);
  await loadWaiting();
  doSearch();
}

// One sentence to keep: what it was, what it is now, and the two buttons.
function sentenceForm(text, onKeep, noText, onNo) {
  const box = document.createElement('div');
  const area = document.createElement('textarea'); area.value = text; area.setAttribute('aria-label', U().label);
  const row = document.createElement('div'); row.className = 'row';
  row.append(button('primary', U().keep, () => onKeep(area.value)), button('soft', noText, onNo));
  box.append(area, row);
  return { box, area };
}

function renderWaiting(force) {
  $('waitingCard').hidden = waiting.length === 0;
  const now = waiting.map(p => p.id).join();
  if (now === waitingShown && !force) return; // keep what the person is typing
  waitingShown = now;
  $('tWaiting').textContent = U().title(waiting.length);
  $('tWaitingSub').textContent = U().sub;
  $('waitingList').replaceChildren(...waiting.map(p => {
    const el = document.createElement('div'); el.className = 'item';
    const body = document.createElement('div'); body.className = 'item-body';
    const ticked = new Set(p.replaces.map(m => m.id));
    const form = sentenceForm(p.text,
      text => decide({ action: 'save', id: p.id, text, replaces: [...ticked] }, ticked.size ? U().kept : U().keptNew),
      U().no, () => decide({ action: 'drop', id: p.id }, U().dropped));
    const old = p.replaces.length ? p.replaces : p.maybe || [];
    if (old.length) form.area.after(line('sub', p.replaces.length ? U().was : U().maybe), ...old.map(m => tickOld(m, ticked)));
    body.append(form.box); el.append(body);
    return el;
  }));
}
function tickOld(m, ticked) {
  const label = document.createElement('label'); label.className = 'tick';
  const box = document.createElement('input'); box.type = 'checkbox'; box.checked = ticked.has(m.id);
  box.onchange = () => { if (box.checked) ticked.add(m.id); else ticked.delete(m.id); };
  label.append(box, ' ' + (m.time ? shortDate(m.time) + '  ' : '') + brief160(withoutDate(m.text)));
  return label;
}
// The last line datedNote adds is for the program, not part of what was said.
const withoutDate = s => String(s || '').replace(/\n(（\d{4}-\d\d-\d\d (改定|记下)[^\n]*）|\((changed|noted) \d{4}-\d\d-\d\d[^\n]*\))\s*$/, '');
const shortDate = t => new Date(t).toLocaleDateString(lang === 'zh' ? 'zh-CN' : 'en-GB', { dateStyle: 'medium' });
const brief160 = s => { s = String(s || '').trim(); return s.length > 160 ? s.slice(0, 160) + '…' : s; };

async function loadWaiting() {
  try {
    const r = await fetch('/api/proposals');
    if (!r.ok) return;
    waiting = (await r.json()).items || [];
  } catch (_) { return; }
  renderWaiting(false);
}

let ai = {};
function renderAI() {
  $('aiTip').hidden = !(ai.paused || ai.last || ai.unusable); // nobody came yet: nothing to say
  const when = ai.last ? new Date(ai.last).toLocaleString(lang === 'zh' ? 'zh-CN' : 'en-GB', { dateStyle: 'medium', timeStyle: 'short' }) : '';
  $('tAI').textContent = ai.paused ? U().aiPaused : ai.unusable ? U().aiUnusable : U().aiToday(ai.today, when);
  $('aiPauseBtn').textContent = ai.paused ? U().aiResume : U().aiPause;
}
async function askAI(change) {
  try {
    const r = await fetch('/api/ai-access', change ? { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(change) } : undefined);
    if (!r.ok) throw new Error(await r.text());
    ai = await r.json(); renderAI();
  } catch (e) { if (change) $('tAI').textContent = U().aiFail + e.message; }
}
$('aiPauseBtn').onclick = () => askAI({ paused: !ai.paused });

// Under a search result: say when it was replaced, else offer to replace it.
function markUpdate(m, el, body, meta) {
  if (m.later) {
    el.classList.add('old');
    body.append(line('later', U().later + m.later_text));
    return;
  }
  if (m.replaces) { const b = document.createElement('span'); b.className = 'badge now'; b.textContent = U().now; meta.prepend(b); }
  const open = button('soft around', U().change, () => {
    const start = U().start(brief(withoutDate(m.text)).replace(/[。.]$/, ''));
    const form = sentenceForm(start,
      text => text.trim() === start.trim() ? sayUnder(U().unfinished) : decide({ action: 'save', text, replaces: [m.id] }, U().kept),
      U().cancel, () => { form.box.remove(); open.hidden = false; });
    const note = line('msg', '');
    const sayUnder = s => { note.textContent = s; };
    form.box.append(note); body.append(form.box);
    open.hidden = true; form.area.focus(); form.area.setSelectionRange(start.length, start.length);
  });
  meta.append(open);
}
window.addEventListener('focus', () => { loadWaiting(); askAI(); });

`
