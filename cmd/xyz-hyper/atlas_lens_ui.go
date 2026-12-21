package main

const liveEvolutionLensOverlayHTML = `<style>
#evoPanel { position:fixed; right:20px; bottom:20px; z-index:22; width:340px; background:rgba(12,17,30,0.9); border:1px solid rgba(243,200,109,0.26); border-radius:16px; padding:14px 16px; backdrop-filter:blur(16px); color:#edf2ff; font-size:12px; display:none; }
#evoPanel h4 { color:#f3c86d; font-size:13px; margin-bottom:8px; display:flex; justify-content:space-between; align-items:center; }
#evoPanel .loopRow { display:grid; grid-template-columns:1fr 1fr; gap:6px; margin:8px 0; }
#evoPanel .step { background:rgba(255,255,255,0.04); border:1px solid rgba(255,255,255,0.08); border-radius:10px; padding:7px 9px; line-height:1.45; }
#evoPanel .step b { color:#7dd3fc; display:block; font-size:11px; margin-bottom:2px; }
#evoPanel .joinList { margin-top:8px; display:flex; flex-direction:column; gap:5px; max-height:110px; overflow:auto; }
#evoPanel .joinItem { background:rgba(243,200,109,0.08); border:1px solid rgba(243,200,109,0.22); border-radius:8px; padding:5px 8px; color:#f8e7b5; font-size:11px; }
</style>
<div id="evoPanel">
  <h4><span>🌌 生命进化闭环 · 经验卡透镜</span><span id="evoClose" style="cursor:pointer;color:#95a3bd">✕</span></h4>
  <div id="evoSummary" style="color:#95a3bd;line-height:1.5">正在读取本仓真实经验卡与痛点...</div>
  <div class="loopRow">
    <div class="step"><b>1. 感知痛点</b><span id="evoSense">-</span></div>
    <div class="step"><b>2. 顺手微变异</b><span>改 1 处小问题或写 3 行经验卡</span></div>
    <div class="step"><b>3. 自然选择</b><span>doctor + gate + 竞态测试筛选</span></div>
    <div class="step"><b>4. 写回基因</b><span id="evoInherit">-</span></div>
  </div>
  <div style="color:#95a3bd;font-size:11px;margin-top:4px">此刻可参与的公开入口（来自 docs/GOOD-FIRST-TASKS.md）：</div>
  <div class="joinList" id="evoTasks"></div>
</div>
<script>
(function(){
  let lensOn = false, lensData = null;
  const bar = document.querySelector('#liveBar .liveBtns');
  const panel = document.getElementById('evoPanel');
  if (bar) {
    const btn = document.createElement('button');
    btn.className = 'liveBtn';
    btn.id = 'btnEvoLens';
    btn.textContent = '🌌 经验卡与进化闭环';
    btn.onclick = async () => {
      lensOn = !lensOn;
      panel.style.display = lensOn ? 'block' : 'none';
      btn.style.background = lensOn ? 'rgba(243,200,109,0.32)' : '';
      if (lensOn && !lensData) {
        try {
          const r = await fetch('/api/lens');
          lensData = await r.json();
          renderEvoPanel(lensData);
        } catch (e) {
          document.getElementById('evoSummary').textContent = '读取失败: ' + e;
        }
      }
    };
    bar.appendChild(btn);
  }
  const closeBtn = document.getElementById('evoClose');
  if (closeBtn) closeBtn.onclick = () => { lensOn = false; panel.style.display = 'none'; };

  function renderEvoPanel(d) {
    document.getElementById('evoSummary').textContent =
      '外环金色菱星 = 公开 .tsv 经验卡（' + d.cartridge_count + ' 份 / ' + d.cartridge_rows + ' 条），青色方星 = 文明决策 ADR（' + d.adr_count + ' 份），均与下方真实代码器官连线。';
    document.getElementById('evoSense').textContent = d.hotspots === 0 ? '0 处红灯热点（健康）' : d.hotspots + ' 处待优化热点';
    document.getElementById('evoInherit').textContent = d.cartridge_rows + ' 条经验 + ' + d.adr_count + ' 项决策已入基因';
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
