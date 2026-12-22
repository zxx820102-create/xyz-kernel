package main

// studioTrustWelcomeHTML is the one small "check now" pill and its card. All visible text comes from the
// Studio dictionary (I18N, zh and en). It never writes anything and never opens by itself: the check
// (every volume opened with the key on this computer) runs only when the person presses the pill.
// The first-star example lives next to the single write box (#note) in the empty-vault message, not here.
const studioTrustWelcomeHTML = `<style>
#xyzTrustDock{position:fixed;right:18px;bottom:16px;z-index:40}
.xyzPill{background:#121826;color:#f3c86d;border:1px solid rgba(243,200,109,0.45);border-radius:999px;padding:7px 13px;font-size:12px;cursor:pointer;box-shadow:0 6px 20px rgba(0,0,0,0.35)}
.xyzPill:hover{background:#1b2438}
#xyzTrustCard{position:fixed;right:18px;bottom:58px;z-index:42;width:min(380px,92vw);background:#101624;color:#edf2ff;border:1px solid rgba(243,200,109,0.38);border-radius:16px;padding:16px;box-shadow:0 16px 40px rgba(0,0,0,0.5);display:none;font-size:13px;line-height:1.55}
#xyzTrustCard h3{margin:0 0 8px;font-size:15px;color:#f3c86d;display:flex;justify-content:space-between;align-items:center}
.xyzPrimaryBtn{background:#f3c86d;color:#0b0e17;border:none;border-radius:999px;padding:8px 16px;font-size:13px;font-weight:600;cursor:pointer}
</style>
<div id="xyzTrustDock">
  <button type="button" class="xyzPill" id="xyzBtnTrust"></button>
</div>
<section id="xyzTrustCard">
  <h3><span id="xyzTrustTitle"></span><button type="button" id="xyzTrustClose" style="background:none;border:none;color:#95a3bd;cursor:pointer">✕</button></h3>
  <div id="xyzTrustBody" role="status" aria-live="polite"></div>
  <div style="margin-top:10px"><button type="button" class="xyzPrimaryBtn" id="xyzTrustRecheck"></button></div>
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
    document.getElementById('xyzTrustClose').setAttribute('aria-label', t.trustClose);
    document.getElementById('xyzTrustRecheck').textContent = t.trustRecheck;
  }

  function renderProof(d) {
    const t = T();
    body.replaceChildren();
    let head;
    if (d.verified_ok) head = line(t.trustOK, 'color:#34d399;font-weight:600;margin-bottom:6px');
    else if (d.list_error) head = line(t.trustNoRead, 'color:#fbbf24;font-weight:600;margin-bottom:6px');
    else if (d.stats_error) head = line(t.trustStatsErr, 'color:#fbbf24;font-weight:600;margin-bottom:6px');
    else head = line(t.trustFail(d.failed_volumes, (d.failed_files || []).join(', ')), 'color:#fbbf24;font-weight:600;margin-bottom:6px');
    body.appendChild(head);
    body.appendChild(line(d.loopback_only ? t.trustLocal : t.trustNotLocal));
    body.appendChild(line(t.trustMcpNote, 'color:#95a3bd;font-size:12px'));
    body.appendChild(line(t.trustCipher(d.cipher)));
    body.appendChild(line(t.trustVols(d.verified_volumes, d.volumes)));
    body.appendChild(line(d.records == null ? (d.stats_error ? t.trustRecsConflict : t.trustRecsUnknown) : t.trustRecs(d.records)));
    body.appendChild(line(t.trustAt(d.checked_at), 'color:#95a3bd;font-size:11px;margin-top:4px'));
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
})();
</script>`
