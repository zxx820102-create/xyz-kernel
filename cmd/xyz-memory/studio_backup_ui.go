package main

// Backing up and bringing a backup in. Candidate wording (候选措辞).
const studioBackupRows = `<div id="backupSteps">
    <h3 id="tBackupHead">备份</h3>
    <div class="sub" id="tBackupNote">第 1 步，存记忆：</div>
    <div class="row"><button class="primary" id="backupFileBtn">存一份记忆备份（下载一个文件）</button></div>
    <div class="msg" id="backupMsg" role="status" aria-live="polite"></div>
    <details class="fold" id="cmdFold" hidden><summary id="tCmd"></summary><div class="text" id="cmdOut"></div></details>
    <div class="sub" id="tKeyNote" style="margin-top:14px">第 2 步，抄钥匙：</div>
    <div class="row"><button class="primary" id="genSharesBtn">生成 3 份恢复份额</button></div>
    <div class="sub" id="tKeyWiz" style="margin-top:10px">每一份默认打码，防旁人偷看；点一下或把鼠标移到某一份上才显示。抄在纸上分开放，只在这一页显示。</div>
    <div class="list" id="sharesOut"></div>
    <div class="msg" id="sharesMsg" role="status" aria-live="polite"></div>
    <div id="checkRow" hidden>
      <div class="sub" id="tCheck">抄完验一下：</div>
      <div class="row">
        <input type="text" id="vA" aria-label="恢复份额 A" placeholder="份额 A (如 1-...)" />
        <input type="text" id="vB" aria-label="恢复份额 B" placeholder="份额 B (如 2-...)" />
        <button class="primary" id="verifySharesBtn">验证能否恢复钥匙</button>
      </div>
    </div>
    </div>
    <h3 id="tRestoreHead">拿回来，或从另一台电脑搬过来</h3>
    <div class="sub" id="tRestoreNote">要拿回来时：</div>
    <div class="row">
      <input type="text" id="shA" aria-label="恢复份额 A" placeholder="份额 A (如 1-...)" />
      <input type="text" id="shB" aria-label="恢复份额 B" placeholder="份额 B (如 2-...)" />
      <button class="primary" id="restoreBtn">用这两份打开一个备份，合进这里</button>
      <input type="file" id="restoreFile" accept=".zip" hidden />
    </div>
    <div class="msg" id="keyWizMsg" role="status" aria-live="polite"></div>
`

const studioScriptBackup = `const BACKUP = {
  zh: {
    head: '备份', headBack: '拿回来，或从另一台电脑搬过来', never: '还没备份过', last: d => '上次备份 ' + d, half: '钥匙还没抄好',
    isBackup: '这是一份记忆备份。先在这里填两份恢复份额（抄在纸上的整行），再点「用这两份打开一个备份」。',
    next: '\n还差一步：点下面的「生成 3 份恢复份额」，把钥匙抄下来、验一下。没有钥匙，这个备份谁也打不开，你也一样。', packing: '正在打包…',
    file: '存一份记忆备份（下载一个文件）', note: '第 1 步，存记忆。钥匙和记忆要分开备份，两样都有才找得回来。',
    keyNote: '第 2 步，抄钥匙。抄一次就够，除非换了钥匙。',
    check: '抄完验一下：别看上面，照着纸，把任意两张上的整行打进来。验过了，才算抄好。',
    done: n => '备份好了：' + n + '，在浏览器的下载文件夹里。它是锁着的，没有钥匙谁也打不开；放到 U 盘或网盘都行，别和抄钥匙的纸放在一起。',
    cmdQ: '会用终端，换电脑时想沿用原来那把钥匙？',
    cmd: c => '在新电脑上先别打开程序，运行下面这一行（程序不叫 xyz-memory 的，换成它的完整位置）：\n' + c,
    fail: '没备份成：',
    restore: '用这两份打开一个备份，合进这里',
    restoreNote: '换了新电脑，或想把另一台电脑的记忆合过来：在下面填那台电脑抄下的任意两份，再选它的备份文件。只会加进来，这里原有的不动。',
    needShares: '先填两份恢复份额，再选备份文件。', working: '正在打开备份…',
    restored: j => '合进来了 ' + j.added + ' 条，本来就有的 ' + j.skipped + ' 条没有重复存。' +
      (j.forgotten_here ? '有 ' + j.forgotten_here + ' 条是你在这里忘掉过的，没有带回来。' : '') +
      (j.unsure_forgotten ? T().unsureForgotten(j.unsure_forgotten) : '') +
      (j.same_key ? '' : '\n这台电脑用的是另一把钥匙：请点「生成 3 份恢复份额」，给这把钥匙也抄一套，旧的那套打不开这里。') +
      (j.forgotten_there ? '\n那台电脑上忘掉过的，认得出的都没有带过来；以后在这里导入聊天导出，也会照样挡住。' : '') +
      (j.may_return ? '\n那台电脑上忘掉过的没有带过来；但它的删除记录没能一起搬来，以后在这里重新导入那时的聊天导出，它们可能会再出现，看到就再忘一次。' : ''),
    restoreFail: '没合进来：'
  },
  en: {
    head: 'Back up', headBack: 'Get it back, or bring it from another computer', never: 'Never backed up', last: d => 'Last backup ' + d, half: 'Key not written down yet',
    isBackup: 'This is a backup of a memory. First fill in two recovery shares here (whole lines from the sheets), then press "Open a backup with these two".',
    next: '\nOne step left: press "Generate 3 Shares" below write the key down and check it. Without the key nobody can open this backup, you included.', packing: 'Packing…',
    file: 'Save a copy of my memory (downloads one file)', note: 'Step 1, the memory. Back up the key and the memory separately; you need both to get everything back.',
    keyNote: 'Step 2, the key. Writing it down once is enough, unless the key changes.',
    check: 'Then check it: without looking above, type in the full lines from any two sheets. Only then is the key safely written down.',
    done: n => 'Backed up: ' + n + ', in your browser\'s download folder. It is locked, and nobody can open it without the key. Keep it on a USB stick or cloud drive, not together with the sheets that hold the key.',
    cmdQ: 'At home in a terminal, and want to keep the same key on a new computer?',
    cmd: c => 'Do not open the program there first; run this line (if the program has another name, use its full path):\n' + c,
    fail: 'Not backed up: ',
    restore: 'Open a backup with these two and add it here',
    restoreNote: 'On a new computer, or to bring in the memories of another one: fill in any two shares written down for that computer below, then pick its backup file. It only adds; what is here stays as it is.',
    needShares: 'First fill in two recovery shares, then pick the backup file.', working: 'Opening the backup…',
    restored: j => 'Added ' + j.added + '; ' + j.skipped + ' were here already and were not stored twice.' +
      (j.forgotten_here ? ' ' + j.forgotten_here + ' had been forgotten here and were left out.' : '') +
      (j.unsure_forgotten ? ' ' + T().unsureForgotten(j.unsure_forgotten) : '') +
      (j.same_key ? '' : '\nThis computer has a key of its own: press "Generate 3 Shares" and write down a set for it too; the old set does not open this one.') +
      (j.forgotten_there ? '\nWhat was forgotten on the other computer was left out wherever it could be recognised, and importing a chat export here later will not bring it back.' : '') +
      (j.may_return ? '\nWhat was forgotten on the other computer was left out, but its deletion record could not be taken along: importing an old chat export here later may bring it back; if you see it, forget it again.' : ''),
    restoreFail: 'Nothing was added: '
  }
};
const B = () => BACKUP[lang];
let backup = null, sharesMade = ''; // the days of the last backup and of the shares; '' for never, null while unknown
function renderBackup() {
  $('backupState').textContent = backup === null ? '' : !backup ? B().never : sharesMade ? B().last(shortDate(backup)) : B().half;
  $('tBackupHead').textContent = B().head; $('tRestoreHead').textContent = B().headBack;
  $('backupFileBtn').textContent = B().file;
  $('tBackupNote').textContent = B().note;
  $('tKeyNote').textContent = B().keyNote; $('tCheck').textContent = B().check;
  $('restoreBtn').textContent = B().restore;
  $('tRestoreNote').textContent = B().restoreNote;
}
async function askBackup() {
  try { const r = await fetch('/api/backup'); if (r.ok) { const j = await r.json(); backup = j.last; sharesMade = j.shares; } } catch (_) {}
  // The notice is there because this could be the only copy. Once memory and key are both backed up it no longer stands in the way.
  if (backup && sharesMade) betaAck = true;
  renderBackup(); renderState();
}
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
    $('backupMsg').textContent = B().done(name) + (sharesMade ? '' : B().next);
    $('cmdFold').hidden = false; $('tCmd').textContent = B().cmdQ; $('cmdOut').textContent = B().cmd(cmd);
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
