package main

// Backing up and bringing a backup in. Candidate wording (候选措辞).
const studioBackupRows = `<div class="sub" id="tBackupNote">第 1 步，存记忆：</div>
    <div class="row"><button class="primary" id="backupFileBtn">存一份记忆备份（下载一个文件）</button></div>
    <div class="msg" id="backupMsg" role="status" aria-live="polite"></div>
    <div class="sub" id="tKeyNote">第 2 步，抄钥匙：</div>
    <div class="row"><button class="primary" id="genSharesBtn">生成 3 份恢复份额</button></div>
    <div class="list" id="sharesOut"></div>
    <div class="msg" id="keyWizMsg" role="status" aria-live="polite" style="white-space:pre-wrap"></div>
    <div class="sub" id="tRestoreNote">要拿回来时：</div>
    <div class="row">
      <input type="text" id="shA" aria-label="恢复份额 A" placeholder="份额 A (如 1-...)" />
      <input type="text" id="shB" aria-label="恢复份额 B" placeholder="份额 B (如 2-...)" />
      <button class="soft" id="restoreBtn">用这两份打开一个备份，合进这里</button>
      <button class="soft" id="verifySharesBtn">验证能否恢复钥匙</button>
      <input type="file" id="restoreFile" accept=".zip" hidden />
    </div>
`

const studioScriptBackup = `const BACKUP = {
  zh: {
    btn: '备份', never: '备份（还没备份过）', last: d => '备份（上次 ' + d + '）', half: '备份（钥匙还没抄）',
    next: '\n还差一步：点下面的「生成 3 份恢复份额」，把钥匙抄下来。没有钥匙，这个备份谁也打不开，你也一样。', packing: '正在打包…',
    file: '存一份记忆备份（下载一个文件）', note: '第 1 步，存记忆。钥匙和记忆要分开备份，两样都有才找得回来。',
    keyNote: '第 2 步，抄钥匙。抄一次就够，除非换了钥匙。',
    done: (n, cmd) => '备份好了：' + n + '，在浏览器的下载文件夹里。它是锁着的，没有钥匙谁也打不开；放到 U 盘或网盘都行，别和抄钥匙的纸放在一起。\n换新电脑时：打开这个程序，点「备份」，填任意两张纸上的整行，再选这个文件，就都回来了。\n会用终端、又想沿用原来那把钥匙的，先别打开程序，运行（程序不叫 xyz-memory 的，换成它的完整位置）：\n' + cmd,
    fail: '没备份成：',
    restore: '用这两份打开一个备份，合进这里',
    restoreNote: '要拿回来时：换了新电脑，或想把另一台电脑的记忆合过来：在下面填那台电脑抄下的任意两份，再选它的备份文件。只会加进来，这里原有的不动。',
    needShares: '先填两份恢复份额，再选备份文件。', working: '正在打开备份…',
    restored: j => '合进来了 ' + j.added + ' 条，本来就有的 ' + j.skipped + ' 条没有重复存。' +
      (j.forgotten_here ? '有 ' + j.forgotten_here + ' 条是你在这里忘掉过的，没有带回来。' : '') +
      (j.unsure_forgotten ? T().unsureForgotten(j.unsure_forgotten) : '') +
      (j.same_key ? '' : '\n这台电脑用的是另一把钥匙：请点「生成 3 份恢复份额」，给这把钥匙也抄一套，旧的那套打不开这里。') +
      (j.forgotten_there ? '\n那台电脑上忘掉过的没有带过来；以后在这里导入聊天导出，也会照样挡住。' : '') +
      (j.may_return ? '\n那台电脑上忘掉过的没有带过来；但它的删除记录没能一起搬来，以后在这里重新导入那时的聊天导出，它们可能会再出现，看到就再忘一次。' : ''),
    restoreFail: '没合进来：'
  },
  en: {
    btn: 'Back up', never: 'Back up (never done yet)', last: d => 'Back up (last ' + d + ')', half: 'Back up (key not written down yet)',
    next: '\nOne step left: press "Generate 3 Shares" below and write the key down. Without the key nobody can open this backup, you included.', packing: 'Packing…',
    file: 'Save a copy of my memory (downloads one file)', note: 'Step 1, the memory. Back up the key and the memory separately; you need both to get everything back.',
    keyNote: 'Step 2, the key. Writing it down once is enough, unless the key changes.',
    done: (n, cmd) => 'Backed up: ' + n + ', in your browser\'s download folder. It is locked, and nobody can open it without the key. Keep it on a USB stick or cloud drive, not together with the sheets that hold the key.\nOn a new computer: open this program, press "Back up", fill in the full lines from any two sheets and pick this file; everything comes back.\nIf you use a terminal and want to keep the same key, do not open the program first and run this (if the program has another name, use its full path):\n' + cmd,
    fail: 'Not backed up: ',
    restore: 'Open a backup with these two and add it here',
    restoreNote: 'To get it back: on a new computer, or to bring in the memories of another one: fill in any two shares written down for that computer below, then pick its backup file. It only adds; what is here stays as it is.',
    needShares: 'First fill in two recovery shares, then pick the backup file.', working: 'Opening the backup…',
    restored: j => 'Added ' + j.added + '; ' + j.skipped + ' were here already and were not stored twice.' +
      (j.forgotten_here ? ' ' + j.forgotten_here + ' had been forgotten here and were left out.' : '') +
      (j.unsure_forgotten ? ' ' + T().unsureForgotten(j.unsure_forgotten) : '') +
      (j.same_key ? '' : '\nThis computer has a key of its own: press "Generate 3 Shares" and write down a set for it too; the old set does not open this one.') +
      (j.forgotten_there ? '\nWhat was forgotten on the other computer was left out, and importing a chat export here later will not bring it back.' : '') +
      (j.may_return ? '\nWhat was forgotten on the other computer was left out, but its deletion record could not be taken along: importing an old chat export here later may bring it back; if you see it, forget it again.' : ''),
    restoreFail: 'Nothing was added: '
  }
};
const B = () => BACKUP[lang];
let backup = null, sharesMade = ''; // the days of the last backup and of the shares; '' for never, null while unknown
function renderBackup() {
  $('backupBtn').textContent = backup === null ? B().btn : !backup ? B().never : sharesMade ? B().last(backup) : B().half;
  $('backupFileBtn').textContent = B().file;
  $('tBackupNote').textContent = B().note;
  $('tKeyNote').textContent = B().keyNote;
  $('restoreBtn').textContent = B().restore;
  $('tRestoreNote').textContent = B().restoreNote;
}
async function askBackup() {
  try { const r = await fetch('/api/backup'); if (r.ok) { const j = await r.json(); backup = j.last; sharesMade = j.shares; } } catch (_) {}
  // The notice is there because this could be the only copy. Once memory and key are both backed up it no longer stands in the way.
  if (backup && sharesMade) { betaAck = true; $('betaAckBtn').hidden = $('tBeta').hidden = true; }
  renderBackup();
}
$('backupBtn').onclick = () => { const c = $('keyWizCard'); c.hidden = false; c.style.display = 'block'; c.scrollIntoView({ block: 'start' }); };
$('backupFileBtn').onclick = async () => {
  $('backupFileBtn').disabled = true; $('backupMsg').textContent = B().packing;
  try {
    const r = await fetch('/api/backup', { method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}' });
    if (!r.ok) throw new Error(await r.text());
    const name = (r.headers.get('Content-Disposition').match(/filename="([^"]+)"/) || [])[1] || 'xyz-memory-backup.zip';
    let cmd = decodeURIComponent(r.headers.get('X-Restore-Command'));
    if (lang === 'zh') cmd = cmd.replace('BACKUP_FILE', '备份文件').replace('SHEET_A', '第一张').replace('SHEET_B', '第二张');
    const a = document.createElement('a'); a.href = URL.createObjectURL(await r.blob()); a.download = name; a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 6e4);
    await askBackup();
    $('backupMsg').textContent = B().done(name, cmd) + (sharesMade ? '' : B().next);
  } catch (e) { if (e instanceof TypeError) lost(); $('backupMsg').textContent = B().fail + e.message; }
  finally { $('backupFileBtn').disabled = false; }
};
$('restoreBtn').onclick = () => {
  if (!$('shA').value.trim() || !$('shB').value.trim()) { $('keyWizMsg').textContent = B().needShares; $('shA').focus(); return; }
  $('restoreFile').click();
};
$('restoreFile').onchange = async e => {
  const f = e.target.files[0]; e.target.value = '';
  if (!f) return;
  $('keyWizMsg').textContent = B().working; $('restoreBtn').disabled = true;
  try {
    const r = await fetch('/api/restore', { method: 'POST', body: f, headers: {
      'Content-Type': 'application/zip', 'X-Share-A': encodeURIComponent($('shA').value), 'X-Share-B': encodeURIComponent($('shB').value) } });
    if (!r.ok) throw new Error(await r.text());
    $('keyWizMsg').textContent = B().restored(await r.json());
    $('shA').value = $('shB').value = '';
    doSearch();
  } catch (e) { if (e instanceof TypeError) lost(); $('keyWizMsg').textContent = B().restoreFail + e.message; }
  finally { $('restoreBtn').disabled = false; }
};

`
