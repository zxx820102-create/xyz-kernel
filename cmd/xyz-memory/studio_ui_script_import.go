package main

// Bringing files and notes into the vault from the page.
const studioScriptImport = `const MAX_IMPORT_MB = 64;
// Asked every time the page opens, at the moment it matters: before the first
// thing is saved.
async function askBeta() {
  return betaAck = await ask(T().betaTitle + '\n\n' + T().beta, T().betaAck);
}
async function importPayload(filename, content, b64, byHand) {
  if (!betaAck) { if (!await askBeta()) { $('msg').textContent = T().betaFirst; return; } }
  $('msg').textContent = T().importing;
  let r;
  try {
    r = await fetch('/api/import', {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(b64 ? {filename, content_b64: b64} : {filename, content, by_hand: !!byHand})
    });
  } catch (_) { lost(); $('msg').textContent = T().notSaved; return; }
  if (r.status === 415) { $('msg').textContent = T().notText; return; }
  if (r.status === 413) { $('msg').textContent = await r.text(); return; }
  if (!r.ok) { $('msg').textContent = (lang === 'zh' ? '导入失败：' : 'Import failed: ') + await r.text(); return; }
  const j = await r.json();
  const kinds = {chatgpt: 'ChatGPT', claude: 'Claude', text: lang === 'zh' ? '笔记' : 'notes', mixed: lang === 'zh' ? '多个来源' : 'several sources'};
  const kn = kinds[j.kind] || j.kind || '';
  const seen = byHand ? '' : j.kind === 'text' ? (lang === 'zh' ? '按笔记存，共 ' + j.found + ' 条。' : 'Kept as a note, ' + j.found + ' in all. ') : kn ? (lang === 'zh' ? '认出是 ' + kn + ' 的导出，共 ' + j.found + ' 条。' : 'Recognised a ' + kn + ' export, ' + j.found + ' in all. ') : '';
  $('msg').textContent = seen + (lang === 'zh'
    ? '存好了 ' + j.added + ' 条（一样的跳过 ' + j.skipped_dup + ' 条）' + (j.enriched ? '，给 ' + j.enriched + ' 条旧记录补上了时间或标题' : '') + '。' + (byHand ? '' : '这是一份副本，原件请别删。')
    : 'Saved ' + j.added + ' (' + j.skipped_dup + ' duplicates skipped)' + (j.enriched ? '; added a time or title to ' + j.enriched + ' older records' : '') + '.' + (byHand ? '' : ' This is a copy; keep your original.'));
  if (byHand) $('msg').textContent = j.added ? T().kept : T().already;
  if (j.resaved) $('msg').textContent += ' ' + T().resaved;
  if (j.blocked_forgotten) $('msg').textContent += ' ' + T().blockedForgotten(j.blocked_forgotten);
  if (j.unsure_forgotten) $('msg').textContent += ' ' + T().unsureForgotten(j.unsure_forgotten);
  if (byHand) $('note').value = ''; // a dropped file must not wipe what is being written
  growBox(); await lookNow();
}

const mediaExt = /\.(wav|mp3|m4a|aac|amr|silk|ogg|oga|opus|flac|aiff?|caf|wma|webm|mp4|mov|avi|mkv|png|jpe?g|gif|webp|heic|heif|bmp|tiff?)$/i;
function isMedia(f) { return /^(audio|image|video)\//.test(f.type || '') || mediaExt.test(f.name || ''); }

// Look at the file before reading it as text: audio read as text turns into garbage.
// A zip is binary, so it goes up as base64 (in chunks: one big fromCharCode call overflows the stack).
function toBase64(buf) {
  const bytes = new Uint8Array(buf); let s = '';
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
  return btoa(s);
}
// Over the limit: ask the server for the same text it sends with a 413, so the command has this vault's real key and folder.
async function showTooBig() {
  try { const r = await fetch('/api/import-help'); if (r.ok) { $('msg').textContent = await r.text(); return; } } catch {}
  $('msg').textContent = T().tooBig(MAX_IMPORT_MB);
}
async function importFile(f) {
  const isZip = /\.zip$/i.test(f.name || '') || /zip/.test(f.type || '');
  if (f.size === 0) { $('msg').textContent = T().emptyFile; return; }
  if (isMedia(f)) { $('msg').textContent = T().notText; return; }
  if (/\.(pdf|docx?|xlsx?|pptx?|pages|numbers|key)$/i.test(f.name || '')) { $('msg').textContent = T().notOffice; return; }
  if (isZip && /^xyz-memory-backup/i.test(f.name)) { openSetting('setBackup'); $('keyWizMsg').textContent = B().isBackup; $('shA').focus(); return; }
  if (isZip) {
    if (f.size > MAX_IMPORT_MB * (1 << 20) * 0.74) { await showTooBig(); return; }
    await importPayload(f.name, '', toBase64(await f.arrayBuffer()));
    return;
  }
  if (f.size > MAX_IMPORT_MB * (1 << 20)) { await showTooBig(); return; }
  let text = await f.text();
  const count = re => (text.match(re) || []).length;
  // Chinese read from the wrong encoding turns into replacement marks; a UTF-8 file with a damaged spot stays mostly Chinese.
  if (count(/\uFFFD/g) > count(/\p{Script=Han}/gu)) text = readOldEncoding(await f.arrayBuffer()) || text;
  await importPayload(f.name, text);
}

// Chinese Windows has long saved .txt as GBK, and Notepad's "Unicode" is UTF-16.
function readOldEncoding(buf) {
  const b = new Uint8Array(buf);
  const name = b[0] === 0xFF && b[1] === 0xFE ? 'utf-16le' : b[0] === 0xFE && b[1] === 0xFF ? 'utf-16be' : 'gb18030';
  try { return new TextDecoder(name, { fatal: true }).decode(buf); } catch { return ''; }
}

// Several files at once: one after the other, and the page says what became of each.
async function importFiles(list) {
  const files = Array.from(list);
  if (files.length === 1) return importFile(files[0]);
  const said = [];
  for (const f of files) {
    await importFile(f);
    if (!betaAck) return; // it said what to do first
    said.push((said.length + 1) + '/' + files.length + ' ' + f.name + (lang === 'zh' ? '：' : ': ') + $('msg').textContent);
    $('msg').textContent = said.join('\n');
  }
}

`
