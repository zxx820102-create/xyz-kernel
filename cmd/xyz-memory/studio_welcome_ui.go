package main

// studioTrustWelcomeHTML is the "check now" button and its card, shown in the settings. All visible text comes from the
// Studio dictionary (I18N, zh and en). It never writes anything and never opens by itself: the check
// (every volume opened with the key on this computer) runs only when the person presses the pill.
// The first-star example lives next to the single write box (#note) in the empty-vault message, not here.
const studioTrustWelcomeHTML = `<div id="xyzTrustDock"><button type="button" class="primary" id="xyzBtnTrust"></button></div>
<section id="xyzTrustCard" class="card" style="display:none;margin-top:12px">
  <strong id="xyzTrustTitle"></strong>
  <div id="xyzTrustBody" class="text" role="status" aria-live="polite"></div>
  <div class="row"><button type="button" class="soft" id="xyzTrustRecheck"></button><button type="button" class="quiet" id="xyzTrustClose"></button></div>
</section>
<script>
(function(){
  const card = document.getElementById('xyzTrustCard');
  const body = document.getElementById('xyzTrustBody');
  let last = null, busy = false;

  function line(text, style) {
    const d = document.createElement('div');
    d.textContent = text;
    if (style) d.style.cssText = style;
    return d;
  }

  function renderLabels() {
    const t = T();
    document.getElementById('xyzBtnTrust').textContent = t.trustBtn;
    document.getElementById('xyzBtnTrust').setAttribute('aria-label', t.trustTitle);
    document.getElementById('xyzTrustTitle').textContent = t.trustTitle;
    document.getElementById('xyzTrustClose').textContent = t.trustClose;
    document.getElementById('xyzTrustRecheck').textContent = t.trustRecheck;
  }

  function renderProof(d) {
    const t = T();
    body.replaceChildren();
    let head;
    if (d.verified_ok) head = line(t.trustOK, 'color:#1d6b47;font-weight:600;margin-bottom:6px');
    else if (d.list_error) head = line(t.trustNoRead, 'color:#9a3412;font-weight:600;margin-bottom:6px');
    else if (d.stats_error) head = line(t.trustStatsErr, 'color:#9a3412;font-weight:600;margin-bottom:6px');
    else head = line(t.trustFail(d.failed_volumes, (d.failed_files || []).join(', ')), 'color:#9a3412;font-weight:600;margin-bottom:6px');
    body.appendChild(head);
    body.appendChild(line(d.loopback_only ? t.trustLocal : t.trustNotLocal));
    body.appendChild(line(t.trustMcpNote, 'color:#756a60;font-size:12px'));
    body.appendChild(line(t.trustCipher(d.cipher)));
    body.appendChild(line(t.trustVols(d.verified_volumes, d.volumes)));
    body.appendChild(line(d.records == null ? (d.stats_error ? t.trustRecsConflict : t.trustRecsUnknown) : t.trustRecs(d.records)));
    body.appendChild(line(t.trustAt(d.checked_at), 'color:#756a60;font-size:11px;margin-top:4px'));
  }

  async function runTrustCheck() {
    if (busy) return;
    busy = true;
    body.textContent = T().trustChecking;
    try {
      const r = await fetch('/api/trust', { credentials: 'same-origin' });
      if (!r.ok) throw new Error(r.status);
      last = await r.json();
      renderProof(last);
    } catch (e) {
      last = null;
      body.textContent = T().trustErr(e);
    } finally {
      busy = false;
    }
  }

  document.getElementById('xyzBtnTrust').onclick = () => {
    const show = card.style.display !== 'block';
    card.style.display = show ? 'block' : 'none';
    if (show) runTrustCheck();
  };
  document.getElementById('xyzTrustClose').onclick = () => { card.style.display = 'none'; };
  document.getElementById('xyzTrustRecheck').onclick = () => runTrustCheck();
  document.getElementById('langBtn').addEventListener('click', () => { renderLabels(); if (last) renderProof(last); });
  renderLabels();
  const slot = document.getElementById('trustSlot'); // its place in the settings
  if (slot && slot.append) slot.append(document.getElementById('xyzTrustDock'), card);
})();
</script>`
