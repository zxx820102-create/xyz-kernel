package main

const studioTrustWelcomeHTML = `<style>
#xyzTrustDock{position:fixed;right:18px;bottom:16px;z-index:40;display:flex;gap:8px;align-items:center}
.xyzPill{background:#121826;color:#f3c86d;border:1px solid rgba(243,200,109,0.45);border-radius:999px;padding:7px 13px;font-size:12px;cursor:pointer;box-shadow:0 6px 20px rgba(0,0,0,0.35)}
.xyzPill:hover{background:#1b2438}
#xyzTrustCard,#xyzWelcomeModal{position:fixed;right:18px;bottom:58px;z-index:42;width:min(380px,92vw);background:#101624;color:#edf2ff;border:1px solid rgba(243,200,109,0.38);border-radius:16px;padding:16px;box-shadow:0 16px 40px rgba(0,0,0,0.5);display:none;font-size:13px;line-height:1.55}
#xyzWelcomeModal h3,#xyzTrustCard h3{margin:0 0 8px;font-size:15px;color:#f3c86d;display:flex;justify-content:space-between;align-items:center}
#xyzWelcomeInput{width:100%;box-sizing:border-box;background:#0a0f1a;color:#edf2ff;border:1px solid rgba(255,255,255,0.18);border-radius:10px;padding:9px 11px;font-size:13px;margin:8px 0}
.xyzChips{display:flex;flex-wrap:wrap;gap:6px;margin:6px 0 10px}
.xyzChip{background:rgba(243,200,109,0.12);color:#f8e7b5;border:1px solid rgba(243,200,109,0.3);border-radius:999px;padding:4px 10px;font-size:11px;cursor:pointer}
.xyzPrimaryBtn{background:#f3c86d;color:#0b0e17;border:none;border-radius:999px;padding:8px 16px;font-size:13px;font-weight:600;cursor:pointer}
#xyzStarCanvas{width:100%;height:110px;display:none;border-radius:10px;background:#080c16;margin-top:10px}
</style>
<div id="xyzTrustDock" aria-label="信息与相信现场验真栏">
  <button type="button" class="xyzPill" id="xyzBtnTrust" aria-label="现场验真本机记忆库">🛡 信息与相信 · 现场验真</button>
  <button type="button" class="xyzPill" id="xyzBtnWelcome" aria-label="打开30秒初见体验">✨ 30秒初见</button>
</div>
<section id="xyzTrustCard" aria-label="本机实时验真结果">
  <h3><span>🛡 信息与相信 · 现场验真</span><button type="button" id="xyzTrustClose" aria-label="关闭验真卡片" style="background:none;border:none;color:#95a3bd;cursor:pointer">✕</button></h3>
  <div id="xyzTrustBody">正在用你的本机钥匙现场验签...</div>
  <div style="margin-top:10px;display:flex;gap:8px">
    <button type="button" class="xyzPrimaryBtn" id="xyzTrustRecheck">立刻重新验真</button>
  </div>
</section>
<section id="xyzWelcomeModal" aria-label="30秒初见温柔迎新">
  <h3><span>✨ 30秒初见 · 点亮你的第一颗星</span><button type="button" id="xyzWelcomeClose" aria-label="关闭初见体验" style="background:none;border:none;color:#95a3bd;cursor:pointer">✕</button></h3>
  <div style="color:#cbd5e1;font-size:12px">写下一句你最不想忘的话，1 秒见证它在本机加密、现场验真、立刻可搜。</div>
  <div class="xyzChips">
    <button type="button" class="xyzChip" data-sample="今天很累，但我还是温柔地走完了这一天。">今天很累但温柔走完了</button>
    <button type="button" class="xyzChip" data-sample="换任何 AI 或电脑，我的记忆都属于我自己。">我的记忆属于我自己</button>
    <button type="button" class="xyzChip" data-sample="把我走过的弯路，变成以后能照亮别人的星光。">走过的路照亮别人</button>
  </div>
  <input id="xyzWelcomeInput" type="text" placeholder="写下一句此刻想留住的话..." aria-label="写下第一句记忆" />
  <div style="display:flex;align-items:center;gap:10px">
    <button type="button" class="xyzPrimaryBtn" id="xyzLightStar">点亮第一颗星</button>
    <span id="xyzWelcomeMsg" style="font-size:12px;color:#f3c86d"></span>
  </div>
  <canvas id="xyzStarCanvas" width="340" height="110"></canvas>
</section>
<script>
(function(){
  const trustCard = document.getElementById('xyzTrustCard');
  const trustBody = document.getElementById('xyzTrustBody');
  const welcomeCard = document.getElementById('xyzWelcomeModal');
  const welcomeMsg = document.getElementById('xyzWelcomeMsg');
  const welcomeInput = document.getElementById('xyzWelcomeInput');
  const starCanvas = document.getElementById('xyzStarCanvas');

  async function runTrustCheck(autoOpenWelcome) {
    trustBody.textContent = '正在用你的本机钥匙现场验签每一个加密卷...';
    try {
      const r = await fetch('/api/trust', { credentials: 'same-origin' });
      const d = await r.json();
      const status = d.verified_ok ? '✅ 全部加密卷验签通过（0 篡改）' : '⚠️ 检测到异常卷（' + d.failed_volumes + ' 卷未通过）';
      trustBody.innerHTML =
        '<div style="color:' + (d.verified_ok ? '#34d399' : '#fbbf24') + ';font-weight:600;margin-bottom:6px">' + status + '</div>' +
        '<div>本机隔离：仅监听 127.0.0.1（不传云端）</div>' +
        '<div>加密方式：' + d.cipher + '</div>' +
        '<div>已验加密卷：' + d.verified_volumes + ' / ' + d.volumes + ' 卷</div>' +
        '<div>真实可搜记忆：' + d.records + ' 条</div>' +
        '<div style="color:#95a3bd;font-size:11px;margin-top:4px">验真时刻：' + d.checked_at + '</div>';
      document.getElementById('xyzBtnTrust').textContent =
        (d.verified_ok ? '🛡 已验真 · ' : '⚠️ 需检查 · ') + d.records + ' 条记忆';
      if (autoOpenWelcome && d.records === 0) {
        welcomeCard.style.display = 'block';
      }
    } catch (e) {
      trustBody.textContent = '现场验真暂时不可用：' + e;
    }
  }

  function drawFirstStar() {
    starCanvas.style.display = 'block';
    const ctx = starCanvas.getContext('2d');
    const w = starCanvas.width, h = starCanvas.height, cx = w / 2, cy = h / 2;
    const golden = 137.508 * Math.PI / 180;
    let step = 1;
    function tick() {
      ctx.clearRect(0, 0, w, h);
      for (let n = 1; n <= step; n++) {
        const r = Math.sqrt(n) * 4.4;
        const a = n * golden;
        ctx.beginPath();
        ctx.arc(cx + Math.cos(a) * r, cy + Math.sin(a) * r, n === 1 ? 3.5 : 1.7, 0, Math.PI * 2);
        ctx.fillStyle = n === 1 ? '#fde047' : 'rgba(243,200,109,0.78)';
        ctx.fill();
      }
      if (step < 89) { step += 3; requestAnimationFrame(tick); }
    }
    requestAnimationFrame(tick);
  }

  document.getElementById('xyzBtnTrust').onclick = () => {
    const show = trustCard.style.display !== 'block';
    trustCard.style.display = show ? 'block' : 'none';
    welcomeCard.style.display = 'none';
    if (show) runTrustCheck(false);
  };
  document.getElementById('xyzTrustClose').onclick = () => { trustCard.style.display = 'none'; };
  document.getElementById('xyzTrustRecheck').onclick = () => runTrustCheck(false);
  document.getElementById('xyzBtnWelcome').onclick = () => {
    const show = welcomeCard.style.display !== 'block';
    welcomeCard.style.display = show ? 'block' : 'none';
    trustCard.style.display = 'none';
  };
  document.getElementById('xyzWelcomeClose').onclick = () => { welcomeCard.style.display = 'none'; };
  document.querySelectorAll('.xyzChip').forEach(btn => {
    btn.onclick = () => { welcomeInput.value = btn.getAttribute('data-sample') || ''; welcomeInput.focus(); };
  });
  document.getElementById('xyzLightStar').onclick = async () => {
    const txt = (welcomeInput.value || '').trim();
    if (!txt) { welcomeMsg.textContent = '先写一句话，或点上面任一示例'; return; }
    welcomeMsg.textContent = '正在本机加密落盘...';
    try {
      const bytes = new TextEncoder().encode(txt);
      let bin = ''; bytes.forEach(b => { bin += String.fromCharCode(b); });
      const b64 = btoa(bin);
      const r = await fetch('/api/import', {
        method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ source: 'text', filename: 'first-star.md', content_b64: b64 })
      });
      if (!r.ok) { welcomeMsg.textContent = '保存未成功（' + r.status + '）'; return; }
      welcomeMsg.textContent = '✨ 已加密点亮第一颗星！正在现场验真...';
      drawFirstStar();
      await runTrustCheck(false);
      const qInput = document.querySelector('input[type="search"], #q');
      if (qInput) {
        qInput.value = txt.slice(0, 6);
        qInput.dispatchEvent(new Event('input', { bubbles: true }));
      }
    } catch (e) {
      welcomeMsg.textContent = '保存失败：' + e;
    }
  };

  runTrustCheck(true);
})();
</script>`
