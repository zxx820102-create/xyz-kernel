package main

// Cartridges of public knowledge: forging, installing, tracing.
const studioScriptCosmos = `$('installCartBtn').onclick = () => $('cartFile').click();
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
$('cosmosBtn').onclick = traceCosmos;
$('cosmosTarget').onkeydown = e => { if (e.key === 'Enter') traceCosmos(); };

`
