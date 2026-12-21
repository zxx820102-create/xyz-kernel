package main

const liveEvolutionLensOverlayHTML = `<style>
#evoPanel { position:fixed; right:20px; bottom:20px; z-index:22; width:340px; background:rgba(12,17,30,0.9); border:1px solid rgba(243,200,109,0.26); border-radius:16px; padding:14px 16px; backdrop-filter:blur(16px); color:#edf2ff; font-size:12px; display:none; }
#evoPanel h4 { color:#f3c86d; font-size:13px; margin-bottom:8px; display:flex; justify-content:space-between; align-items:center; }
#evoPanel #evoClose { background:none; border:0; color:#95a3bd; cursor:pointer; font-size:13px; }
#evoPanel .loopRow { display:grid; grid-template-columns:1fr 1fr; gap:6px; margin:8px 0; }
#evoPanel .step { background:rgba(255,255,255,0.04); border:1px solid rgba(255,255,255,0.08); border-radius:10px; padding:7px 9px; line-height:1.45; }
#evoPanel .step b { color:#7dd3fc; display:block; font-size:11px; margin-bottom:2px; }
#evoPanel .joinList { margin-top:8px; display:flex; flex-direction:column; gap:5px; max-height:110px; overflow:auto; }
#evoPanel .joinItem { background:rgba(243,200,109,0.08); border:1px solid rgba(243,200,109,0.22); border-radius:8px; padding:5px 8px; color:#f8e7b5; font-size:11px; }
</style>
<div id="evoPanel">
  <h4><span>经验卡与决策记录 · 本仓读数</span><button id="evoClose" type="button" aria-label="关闭面板（Esc）">✕</button></h4>
  <div id="evoSummary" style="color:#95a3bd;line-height:1.5">正在读取本仓的经验卡与决策记录…</div>
  <div class="loopRow">
    <div class="step"><b>读到的：分支偏密的函数</b><span id="evoSense">-</span></div>
    <div class="step"><b>读到的：经验卡与决策记录</b><span id="evoInherit">-</span></div>
    <div class="step"><b>建议做法（说明，不是读数）</b><span>改 1 处小问题，或写 3 行经验卡</span></div>
    <div class="step"><b>建议做法（说明，不是读数）</b><span>提交前跑 doctor 和 gate，看有没有变红</span></div>
  </div>
  <div style="color:#95a3bd;font-size:11px;margin-top:4px">公开入口（读自 docs/GOOD-FIRST-TASKS.md 的标题）：</div>
  <div class="joinList" id="evoTasks"></div>
</div>
<script>
(function(){
  let lensOn = false, lensData = null;
  const setLens = (on) => {
    lensOn = on;
    panel.style.display = on ? 'block' : 'none';
    const b = document.getElementById('btnEvoLens');
    if (b) { b.style.background = on ? 'rgba(243,200,109,0.32)' : ''; b.setAttribute('aria-pressed', on ? 'true' : 'false'); }
  };
  const bar = document.querySelector('#liveBar .liveBtns');
  const panel = document.getElementById('evoPanel');
  if (bar) {
    const btn = document.createElement('button');
    btn.className = 'liveBtn';
    btn.id = 'btnEvoLens';
    btn.textContent = '🌌 经验卡与决策记录';
    btn.onclick = async () => {
      setLens(!lensOn);
      if (!lensOn) return;
      try {
        const r = await fetch('/api/lens');
        if (!r.ok) throw new Error('服务返回 ' + r.status);
        lensData = await r.json();
        renderEvoPanel(lensData);
      } catch (e) {
        lensData = null;
        document.getElementById('evoSummary').textContent = '读取失败：' + e.message;
      }
    };
    bar.appendChild(btn);
  }
  const closeBtn = document.getElementById('evoClose');
  if (closeBtn) closeBtn.onclick = () => setLens(false);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && lensOn) setLens(false); });

  function renderEvoPanel(d) {
    const box0 = document.getElementById('evoTasks');
    if (!d.scanned) {
      document.getElementById('evoSummary').textContent = '当前目录不是仓库（没找到 kernel/），未读取。';
      document.getElementById('evoSense').textContent = '未读取';
      document.getElementById('evoInherit').textContent = '未读取';
      box0.innerHTML = '';
      return;
    }
    document.getElementById('evoSummary').textContent =
      '金色菱星 = .tsv 经验卡（' + d.cartridge_count + ' 份 / ' + d.cartridge_rows + ' 条），青色方星 = 决策记录 ADR（' + d.adr_count + ' 份）；按文件名与关键词连到代码文件，连线只是文字里提到过，不代表调用关系。';
    document.getElementById('evoSense').textContent = d.hotspots + ' 处';
    document.getElementById('evoInherit').textContent = '读到 ' + d.cartridge_rows + ' 条经验卡、' + d.adr_count + ' 份决策记录（只读，没有写回）';
    const box = document.getElementById('evoTasks');
    box.innerHTML = '';
    (d.open_task_hints || []).forEach(h => {
      const div = document.createElement('div');
      div.className = 'joinItem';
      div.textContent = '✦ ' + h;
      box.appendChild(div);
    });
  }

  // Draw real experience cartridges & ADRs as outer breathing ring connected to live kernel organs
  function drawLensOverlay() {
    if (lensOn && lensData && typeof fc !== 'undefined' && typeof fctx !== 'undefined' && typeof pos !== 'undefined') {
      const w = fc.clientWidth, h = fc.clientHeight, cx = w / 2, cy = h / 2;
      const outerR = Math.min(w, h) * 0.46;
      const assets = lensData.assets || [];
      const pulse = 0.5 + 0.5 * Math.sin(Date.now() / 900);
      assets.forEach((a, idx) => {
        const ang = (idx / Math.max(1, assets.length)) * Math.PI * 2 - Math.PI / 2;
        const x = cx + Math.cos(ang) * outerR, y = cy + Math.sin(ang) * outerR;
        const col = a.kind === 'cartridge' ? '#f3c86d' : '#38bdf8';
        (a.targets || []).forEach(t => {
          const dst = pos[t];
          if (!dst) return;
          fctx.save();
          fctx.beginPath();
          fctx.moveTo(x, y);
          fctx.quadraticCurveTo(cx, cy, dst.x, dst.y);
          fctx.strokeStyle = a.kind === 'cartridge' ? 'rgba(243,200,109,'+(0.22+0.18*pulse)+')' : 'rgba(56,189,248,'+(0.16+0.14*pulse)+')';
          fctx.lineWidth = a.kind === 'cartridge' ? 1.5 : 1.0;
          fctx.setLineDash([3, 4]);
          fctx.stroke();
          fctx.restore();
        });
        fctx.save();
        fctx.translate(x, y);
        fctx.fillStyle = col;
        if (a.kind === 'cartridge') {
          fctx.rotate(Math.PI / 4);
          fctx.fillRect(-5, -5, 10, 10);
        } else {
          fctx.fillRect(-4.5, -4.5, 9, 9);
        }
        fctx.restore();
        fctx.font = '11px -apple-system,sans-serif';
        fctx.fillStyle = col;
        const label = (a.kind === 'cartridge' ? '✦ ' : '◆ ') + a.title.slice(0, 18);
        fctx.fillText(label, x + 9, y + 4);
      });
    }
    requestAnimationFrame(drawLensOverlay);
  }
  requestAnimationFrame(drawLensOverlay);
})();
</script>`
