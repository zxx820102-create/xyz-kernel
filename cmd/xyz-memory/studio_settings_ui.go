package main

// The settings: what is needed now and then, one line each with how things
// stand, and the controls inside. Candidate wording (候选措辞).
const studioSettings = `<div id="settings" hidden>
    <h2 id="tSettings">设置</h2>
    <div style="height:14px"></div>

    <details class="set" id="setBackup">
      <summary><span id="tSetBackup">备份与换电脑</span><span class="sub" id="backupState"></span></summary>
      <div class="in" id="keyWizCard">
` + studioBackupRows + `      </div>
    </details>

    <details class="set" id="setAI">
      <summary><span id="tSetAI">连接我的 AI</span><span class="sub" id="aiState"></span></summary>
      <div class="in" id="connectAICard">
        <div class="text" id="tConnectAI">数据存在本机；你让 AI 读到的内容会发给那家 AI 服务。</div>
        <div class="row">
          <button class="primary" id="claudeCodeBtn">用 Claude Code：复制一行命令</button>
          <button class="soft" id="copyAICfgBtn">用 Claude 桌面版等：复制配置</button>
        </div>
        <textarea id="aiCfgOut" readonly aria-label="MCP 配置 JSON（只读，可复制）" hidden></textarea>
        <div class="msg" id="aiCfgMsg" role="status" aria-live="polite"></div>
        <div id="aiTip" hidden>
          <div class="row"><span class="text" id="tAI" role="status" aria-live="polite" style="flex:1;min-width:220px"></span>
          <button class="soft" id="aiPauseBtn">暂停 AI 读取</button></div>
        </div>
      </div>
    </details>

    <details class="set" id="setDaily">
      <summary><span id="tSetDaily">每天问一条旧的</span><span class="sub" id="dailyState"></span></summary>
      <div class="in">
        <div class="text" id="tDaily"></div>
        <div class="row"><button class="soft" id="dailyBtn">先别问了</button></div>
        <div class="msg" id="dailyMsg" role="status" aria-live="polite"></div>
      </div>
    </details>

    <details class="set" id="returnTip">
      <summary><span id="tSetIcon">桌面图标</span><span class="sub" id="iconState"></span></summary>
      <div class="in">
        <div class="text" id="tReturn" role="status" aria-live="polite"></div>
        <div class="row"><button class="primary" id="iconBtn">在桌面放一个图标</button></div>
      </div>
    </details>

    <details class="set" id="setCheck">
      <summary><span id="tSetCheck">查一查有没有坏</span></summary>
      <div class="in" id="trustSlot"></div>
    </details>

    <details class="set" id="setLang">
      <summary><span id="tSetLang">语言</span><span class="sub" id="langState"></span></summary>
      <div class="in"><button class="soft" id="langBtn">EN / 中文</button></div>
    </details>

    <details class="set" id="cosmosCard">
      <summary><span id="tCosmosTitle">因果卡带（给懂电脑的人）</span><span class="sub" id="cosmosMeta"></span></summary>
      <div class="in">
        <div class="row">
          <button class="soft" id="starterCartBtn">装载示范卡带</button>
          <button class="soft" id="forgeToggleBtn">铸造 .xyz 卡带</button>
          <button class="soft" id="installCartBtn">安装 .xyz 卡带</button>
          <input type="file" id="cartFile" accept=".xyz" hidden />
        </div>
        <div id="forgeBox" class="card" style="display:none;margin-top:10px">
          <div class="row" style="margin-top:0">
            <input type="text" id="forgeName" aria-label="卡带名" placeholder="卡带名（如 physics / clinic / family）" />
            <button class="primary" id="forgeMountBtn">铸造并挂载</button>
            <button class="soft" id="forgeDlBtn">铸造并导出 .xyz</button>
          </div>
          <textarea id="forgeText" aria-label="因果内容，每行一条" placeholder="每行一条因果：起点 -> 终点 | 机制说明 | 来源（或直接粘贴 16 列标准 TSV）"></textarea>
        </div>
        <div class="row" id="cosmosQueryRow" style="display:none">
          <select id="cosmosCart" aria-label="选择卡带" style="display:none"></select>
          <input type="text" id="cosmosTarget" aria-label="要追溯的节点名或 ID" placeholder="输入任意节点名或 ID，离线追溯完整因果链…" />
          <button class="primary" id="cosmosBtn">追溯因果链</button>
        </div>
        <div class="row" id="cosmosChips" style="display:none"></div>
        <div class="msg" id="cosmosMsg"></div>
        <div class="list" id="cosmosOut"></div>
      </div>
    </details>
  </div>`

const studioScriptSettings = `const SETTINGS = {
  zh: {
    title: '设置', back: '回到记忆', backup: '备份与换电脑', ai: '连接我的 AI', icon: '桌面图标', check: '查一查有没有坏', lang: '语言',
    aiNone: '还没有 AI 来过', aiPausedState: '已暂停', aiSeen: n => '今天来过 ' + n + ' 次', aiLast: d => '上次来是 ' + d,
    iconYes: '放好了', iconNo: '还没放', iconFix: '要看一下',
    later: '以后再说', why: '把你的 AI 接上，它就能先来这里查，不用你重讲。', whyGo: '连接我的 AI',
    whyBackup: '这些只存在这台电脑里。备份一次，电脑坏了也找得回来。', goBackup: '去备份', stale: d => '上次备份是 ' + d + '，过去一个多月了。', half: '备份存好了，钥匙还没抄好、验过。没有钥匙，备份打不开。', goKey: '去抄钥匙',
    daily: '每天问一条旧的', dailyAsk: (d, s) => d + '你记下：\n「' + s + '」\n到今天还算数吗？', dailyStill: '还算数', dailyChanged: '改主意了', dailyNot: '今天先不问',
    dailyThanks: '好，记下了：到今天还算数。明天再问你一条。', dailyOn: (s, c) => s + c ? '问过 ' + (s + c) + ' 条，改了 ' + c + ' 条' : '开着', dailyOffState: '关着', dailyStop: '先别问了', dailyStart: '每天问我一条',
    dailyWhy: '改了主意却没记下，以后就找不对。所以每天拿一条你至少三天前自己记下的短话来问：还算数吗？\n点「还算数」，以后搜到它，会写着哪天确认过；点「改主意了」，写下现在的说法，以后先看到新的。聊天记录和长文件不问。',
    dailyFail: '没改成：'
  },
  en: {
    title: 'Settings', back: 'Back to my memory', backup: 'Back up and move', ai: 'Connect my AI', icon: 'Desktop icon', check: 'Check for damage', lang: 'Language',
    aiNone: 'No AI has come yet', aiPausedState: 'Paused', aiSeen: n => 'Came ' + n + (n === 1 ? ' time' : ' times') + ' today', aiLast: d => 'Last came ' + d,
    iconYes: 'In place', iconNo: 'Not there yet', iconFix: 'Needs a look',
    later: 'Later', why: 'Connect your AI and it can look here first, so you need not explain things again.', whyGo: 'Connect my AI',
    whyBackup: 'These are only on this computer. Back up once, and they survive it breaking.', goBackup: 'Back up', stale: d => 'The last backup was on ' + d + ', over a month ago.', half: 'The backup is saved, but the key is not written down and checked. Without the key it cannot be opened.', goKey: 'Write down the key',
    daily: 'One old note a day', dailyAsk: (d, s) => 'On ' + d + ' you noted:\n"' + s + '"\nDoes it still hold?', dailyStill: 'It still holds', dailyChanged: 'I changed my mind', dailyNot: 'Not today',
    dailyThanks: 'Noted: it still holds today. Tomorrow there will be another one.', dailyOn: (s, c) => s + c ? 'Asked about ' + (s + c) + ', changed ' + c : 'On', dailyOffState: 'Off', dailyStop: 'Stop asking', dailyStart: 'Ask me one a day',
    dailyWhy: 'A change of mind that is not written down cannot be found later. So once a day you see one short note you wrote at least three days ago, and are asked whether it still holds.\nPress "It still holds" and a search shows the day you confirmed it; press "I changed my mind", write what it is now, and that comes first from then on. Chats and long files are not asked about.',
    dailyFail: 'Not changed: '
  }
};
const S = () => SETTINGS[lang];
let nudgeOff = ''; // 以后再说: the day it was pressed; a page left open asks again the next day
const todayIs = () => new Date().toDateString();

// The browser's Back button leaves the settings, not the program.
function showSettings(open, back) {
  if (open && $('settings').hidden) history.pushState({ settings: true }, '');
  else if (!open && !$('settings').hidden && !back) { history.back(); return; } // popstate closes it
  $('moreBtn').setAttribute('aria-expanded', String(open));
  $('moreBtn').textContent = open ? S().back : T().more;
  $('settings').hidden = !open; $('room').hidden = open;
  scrollTo(0, 0);
}
window.onpopstate = () => showSettings(false, true);
function openSetting(id) {
  showSettings(true);
  $(id).open = true;
  $(id).scrollIntoView({ block: 'start' });
  $(id).querySelector('summary').focus({ preventScroll: true });
}

// The one line of how things stand, under the name.
function renderState() {
  const parts = total ? [T().stats(0, total)] : [];
  if (total && ai.paused) parts.push(U().aiPause + '：' + S().aiPausedState);
  else if (total && ai.today) parts.push('AI ' + S().aiSeen(ai.today));
  if (total && backup) parts.push(B().last(shortDate(backup)));
  $('stats').textContent = parts.join(' · ');
  $('aiState').textContent = ai.paused ? S().aiPausedState : ai.today ? S().aiSeen(ai.today) : ai.last ? S().aiLast(shortDate(ai.last)) : S().aiNone;
  $('backupSteps').hidden = total === 0; // nothing to back up yet: this computer is where things are brought to
  $('iconState').textContent = { ready: S().iconYes, absent: S().iconNo }[iconInfo.state] || (iconInfo.state ? S().iconFix : '');
  $('dailyState').textContent = daily.off ? S().dailyOffState : S().dailyOn(daily.still, daily.changed);
  $('dailyBtn').textContent = daily.off ? S().dailyStart : S().dailyStop;
  $('langState').textContent = lang === 'zh' ? '中文' : 'English';
  renderNudge();
}

// nextStep: the one thing most worth doing now, first what costs one click and
// brings the person back, then what a broken computer would take away.
function nextStep() {
  if (nudgeOff === todayIs() || !total || studioStopped || waiting.length || asked()) return null; // not while something is going on
  if (daily.item) return dailyStep(daily.item);
  if (iconInfo.state === 'absent') return [T().iconAsk, T().iconAdd, () => askIcon('add')];
  if (backup === '') return [S().whyBackup, S().goBackup, () => openSetting('setBackup')];
  if (backup && !sharesMade) return [S().half, S().goKey, () => openSetting('setBackup')];
  if (backup && Date.now() - new Date(backup) > 35 * 864e5) return [S().stale(shortDate(backup)), S().goBackup, () => openSetting('setBackup')];
  if (ai.paused === false && !ai.last) return [S().why, S().whyGo, () => openSetting('setAI')];
  return null;
}
function renderNudge() {
  const step = nextStep();
  $('nudge').hidden = !step;
  if (!step) return;
  const [text, label, go, alt, altGo, later] = step;
  $('tNudge').textContent = text; $('nudgeBtn').textContent = label; $('nudgeBtn').onclick = go;
  $('nudgeAlt').hidden = !alt; $('nudgeAlt').textContent = alt || ''; $('nudgeAlt').onclick = altGo || null;
  $('nudge').classList.toggle('wide', !!alt);
  $('nudgeLater').textContent = alt ? S().dailyNot : S().later;
  $('nudgeLater').onclick = () => { nudgeOff = todayIs(); if (later) later(); renderNudge(); $('note').focus(); };
}

// One old note a day (daily_ask.go).
let daily = { still: 0, changed: 0 };
async function askDaily(body) {
  try {
    const r = await fetch('/api/daily', body ? { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body) } : undefined);
    if (!r.ok) throw new Error(await r.text());
    daily = await r.json();
  } catch (e) {
    if (e instanceof TypeError) lost();
    else if (body) askDaily(); // refused: something changed since, so show how things stand
    if (body) $('off' in body ? 'dailyMsg' : 'msg').textContent = S().dailyFail + e.message;
    return false;
  }
  renderState();
  return true;
}
function shutForm() { $('nudgeForm').hidden = true; $('nudge').classList.remove('writing'); }
function dailyStep(m) {
  const key = 'daily ' + m.id;
  if (!drafts.has(key)) shutForm();
  return [S().dailyAsk(when(m.time), withoutDate(m.text)), S().dailyStill,
    async () => { if (await askDaily({ id: m.id, answer: 'still' })) $('msg').textContent = S().dailyThanks; doSearch(); },
    S().dailyChanged,
    () => {
      const start = U().start(brief(nowPart(withoutDate(m.text))).replace(/[。.]$/, ''));
      if (!drafts.has(key)) drafts.set(key, { text: start, start });
      const shut = () => { drafts.delete(key); shutForm(); };
      const form = sentenceForm(drafts.get(key), async (text, say) => {
        if (text.trim() === start.trim()) { say(U().unfinished); return; }
        if (await decide({ action: 'save', text, replaces: [m.id] }, key, U().kept, say)) { shut(); await askDaily({ id: m.id, answer: 'changed' }); }
      }, U().cancel, shut);
      $('nudgeForm').replaceChildren(form.box); $('nudgeForm').hidden = false; $('nudge').classList.add('writing');
      form.area.focus(); form.area.setSelectionRange(form.area.value.length, form.area.value.length);
    },
    () => askDaily({ id: m.id, answer: 'later' })];
}
$('dailyBtn').onclick = () => askDaily({ off: !daily.off });
$('moreBtn').onclick = () => showSettings($('moreBtn').getAttribute('aria-expanded') !== 'true');
$('moveInBtn').onclick = () => { openSetting('setBackup'); $('shA').focus(); };

function applySettingsLang() {
  $('tSettings').textContent = S().title;
  $('moreBtn').textContent = $('settings').hidden ? T().more : S().back;
  $('tSetBackup').textContent = S().backup; $('tSetAI').textContent = S().ai; $('tSetIcon').textContent = S().icon;
  $('tSetDaily').textContent = S().daily; $('tDaily').textContent = S().dailyWhy;
  $('tSetCheck').textContent = S().check; $('tSetLang').textContent = S().lang;
  $('moveInBtn').textContent = T().moveIn;
  renderState();
}

// A question that must be answered before going on. The buttons say what they
// do. Whatever cannot be undone starts on the button that does nothing.
function ask(text, yes, careful) {
  return new Promise(resolve => {
    const box = $('askBox');
    $('askText').textContent = text; $('askYes').textContent = yes; $('askNo').textContent = T().cancel;
    let answer = false;
    $('askYes').onclick = () => { answer = true; box.close(); };
    $('askNo').onclick = () => box.close();
    box.onclose = () => resolve(answer); // Esc closes it too: that is a no
    box.showModal();
    $(careful ? 'askNo' : 'askYes').focus();
  });
}

$('claudeCodeBtn').onclick = async () => {
  const r = await fetch('/api/mcp-config?format=guide');
  if (!r.ok) { $('aiCfgMsg').textContent = await r.text(); return; }
  showConfig((await r.json()).claude_code.add_command, T().claudeCodeCopied, T().claudeCodeManual);
};
$('copyAICfgBtn').onclick = async () => {
  const r = await fetch('/api/mcp-config');
  if (!r.ok) { $('aiCfgMsg').textContent = await r.text(); return; }
  showConfig(await r.text(), T().aiCfgCopied + T().aiCfgNext, T().aiCfgManual + T().aiCfgNext);
};
async function showConfig(text, copied, byHand) {
  $('aiCfgOut').hidden = false; $('aiCfgOut').value = text;
  try { await navigator.clipboard.writeText(text); $('aiCfgMsg').textContent = copied; }
  catch { $('aiCfgMsg').textContent = byHand; $('aiCfgOut').select(); }
}

// The desktop icon: the page only shows what the server found; nothing is written until the button is pressed.
function renderIcon() {
  const t = T(), s = iconInfo.state;
  $('returnTip').hidden = !s;
  $('tReturn').textContent = {
    absent: t.iconAsk, old: t.iconOld, temp: t.iconTemp, taken: t.iconTaken(iconInfo.name),
    ready: t.iconReady(iconInfo.name) + (iconInfo.os === 'linux' ? t.iconLinux : '')
  }[s] || '';
  $('iconBtn').hidden = !['absent', 'ready', 'old'].includes(s);
  $('iconBtn').className = s === 'absent' ? 'primary' : 'soft';
  $('iconBtn').textContent = s === 'absent' ? t.iconAdd : t.iconRemove;
}
async function askIcon(action) {
  const b = $('iconBtn');
  b.disabled = $('nudgeBtn').disabled = true;
  if (action) $('tReturn').textContent = $('tNudge').textContent = T().iconWait;
  let fail = '';
  try {
    const r = await fetch('/api/desktop-icon', action ? { method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({action}) } : {});
    if (r.ok) iconInfo = await r.json(); else fail = await r.text();
  } catch (e) { fail = e.message; }
  renderIcon(); renderState();
  if (action && fail) $('tReturn').textContent = T().iconFail + fail;
  if (action) $('msg').textContent = $('tReturn').textContent;
  b.disabled = $('nudgeBtn').disabled = false;
}
$('iconBtn').onclick = () => askIcon(iconInfo.state === 'absent' ? 'add' : 'remove');
$('stopStudioBtn').onclick = async () => {
  if (!await ask(((unsaved() && !boxIsKept) || halfDone() ? T().stopDraft : '') + (iconInfo.state === 'absent' ? T().stopNoIcon : '') + T().stopConfirm, T().stopBtn, unsaved())) return;
  const b = $('stopStudioBtn');
  b.disabled = true;
  const say = s => { showSettings(false, true); $('msg').textContent = s; $('msg').scrollIntoView({ block: 'center' }); };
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
  document.querySelectorAll('#room, #settings, .hdr-right, #stats, #bar').forEach(e => { e.hidden = true; });
  $('stoppedCard').hidden = false;
  $('stoppedMsg').textContent = (lang === 'en' ? j.message_en : j.message_zh) || T().stopped;
  scrollTo(0, 0);
};

`
