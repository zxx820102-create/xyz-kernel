package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func registerLHIRoutes(mux *http.ServeMux, hub *sseHub) {
	var mu sync.Mutex
	ledger := core.NewLoveIndexLedger(100.0)
	pubA, privA, _ := ed25519.GenerateKey(rand.Reader)
	pubB, privB, _ := ed25519.GenerateKey(rand.Reader)
	pubW, privW, _ := ed25519.GenerateKey(rand.Reader)
	ledger.RegisterActor("giver", pubA)
	ledger.RegisterActor("recipient", pubB)
	ledger.RegisterActor("witness", pubW)

	// Seed 3 initial verified candles so the K-line chart immediately shows real co-signed history
	seedEvents := []struct {
		day  int64
		kind core.LoveEventKind
		mag  float64
		cal  float64
		note string
	}{
		{1, core.EventVerifiedCare, 4.0, 0.94, "community mutual aid"},
		{1, core.EventCrisisShock, 2.5, 0.90, "local supply disruption"},
		{2, core.EventHealingOutcome, 5.5, 0.96, "open healing clinic"},
		{3, core.EventCrisisShock, 5.0, 0.92, "regional conflict shock"},
		{3, core.EventVerifiedCare, 3.5, 0.95, "emergency relief convoy"},
		{4, core.EventHealingOutcome, 7.0, 0.98, "reconciliation & recovery"},
	}
	for _, s := range seedEvents {
		gID, gPriv := "giver", privA
		if s.kind == core.EventCrisisShock {
			gID, gPriv = "witness", privW
		}
		if ev, err := core.CreateCoSignedLoveEvent(s.day, s.kind, gID, gPriv, "recipient", privB, s.mag, s.cal, s.note); err == nil {
			_ = ledger.IngestEvent(ev)
		}
	}
	curBucket := int64(4)

	snapshot := func() map[string]any {
		candles := make([]core.LoveCandle, 0, len(ledger.BucketOrder))
		for _, b := range ledger.BucketOrder {
			if c, ok := ledger.Candles[b]; ok {
				candles = append(candles, *c)
			}
		}
		return map[string]any{
			"current_index": ledger.CurrentIndex,
			"candles":       candles,
		}
	}

	mux.HandleFunc("/api/lhi/state", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		snap := snapshot()
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snap)
	})

	mux.HandleFunc("/api/lhi/event", func(w http.ResponseWriter, r *http.Request) {
		kindParam := r.URL.Query().Get("kind")
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Query().Get("nextday") == "1" {
			curBucket++
		}
		kind := core.EventVerifiedCare
		mag, cal, note := 4.5, 0.95, "live co-signed mutual care"
		gID, gPriv := "giver", privA
		switch kindParam {
		case "heal":
			kind = core.EventHealingOutcome
			mag, cal, note = 6.5, 0.98, "live verified healing outcome"
		case "crisis":
			kind = core.EventCrisisShock
			mag, cal, note = 5.5, 0.92, "live witness-verified crisis shock"
			gID, gPriv = "witness", privW
		}
		note = fmt.Sprintf("%s #%d", note, time.Now().UnixNano()%100000)
		ev, err := core.CreateCoSignedLoveEvent(curBucket, kind, gID, gPriv, "recipient", privB, mag, cal, note)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if err := ledger.IngestEvent(ev); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		snap := snapshot()
		hub.broadcast(liveTraceEvent{
			Timestamp: time.Now().Format("15:04:05.000"),
			Kind:      "lhi",
			Summary:   fmt.Sprintf("LHI 爱与疗愈指数 %.2f (%s, id=%s)", ledger.CurrentIndex, kind, ev.EventID[:8]),
			Edges:     []string{"love_index_ledger.go->nervous_mesh_sync.go"},
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snap)
	})
}

const liveLHIOverlayHTML = `<style>
#lhiDock { position:fixed; right:20px; bottom:20px; z-index:22; width:360px; background:rgba(10,14,24,0.90); border:1px solid rgba(243,200,109,0.35); border-radius:16px; padding:12px 14px; backdrop-filter:blur(16px); color:#edf2ff; }
#lhiHead { display:flex; justify-content:space-between; align-items:center; margin-bottom:8px; }
#lhiVal { font-size:18px; font-weight:700; color:#f3c86d; font-family:ui-monospace,Menlo,monospace; }
#lhiCanvas { width:100%; height:130px; display:block; background:rgba(255,255,255,0.02); border-radius:10px; margin-bottom:8px; }
.lhiBtns { display:flex; gap:6px; flex-wrap:wrap; }
.lhiBtn { flex:1; background:rgba(255,255,255,0.06); border:1px solid rgba(255,255,255,0.12); color:#edf2ff; padding:5px 8px; border-radius:8px; font-size:11px; cursor:pointer; }
.lhiBtn:hover { border-color:#f3c86d; color:#f3c86d; }
</style>
<div id="lhiDock">
  <div id="lhiHead">
    <span style="font-size:12px;color:#95a3bd;">💛 爱与疗愈指数 (LHI 实况 K 线)</span>
    <span id="lhiVal">100.00</span>
  </div>
  <canvas id="lhiCanvas" width="332" height="130"></canvas>
  <div class="lhiBtns">
    <button class="lhiBtn" onclick="lhiAct('care',0)">💛 +联签互助</button>
    <button class="lhiBtn" onclick="lhiAct('heal',1)">🌿 新一日疗愈</button>
    <button class="lhiBtn" onclick="lhiAct('crisis',0)">⚠️ 危机冲击</button>
  </div>
</div>
<script>
function drawLHIKLine(data) {
  document.getElementById('lhiVal').textContent = data.current_index.toFixed(2);
  const c = document.getElementById('lhiCanvas'), ctx = c.getContext('2d');
  const W = c.width, H = c.height;
  ctx.clearRect(0, 0, W, H);
  const arr = data.candles || [];
  if (!arr.length) return;
  let mn = Infinity, mx = -Infinity;
  arr.forEach(k => { if (k.low < mn) mn = k.low; if (k.high > mx) mx = k.high; });
  const pad = Math.max(0.5, (mx - mn) * 0.15); mn -= pad; mx += pad;
  const yOf = v => H - 14 - ((v - mn) / (mx - mn)) * (H - 28);
  const step = W / Math.max(arr.length + 1, 5);
  arr.forEach((k, i) => {
    const x = step * (i + 1), up = k.close >= k.open;
    const col = up ? '#34d399' : '#fb7185';
    ctx.strokeStyle = col; ctx.lineWidth = 1.6;
    ctx.beginPath(); ctx.moveTo(x, yOf(k.high)); ctx.lineTo(x, yOf(k.low)); ctx.stroke();
    const y1 = yOf(k.open), y2 = yOf(k.close);
    ctx.fillStyle = col;
    ctx.fillRect(x - 7, Math.min(y1, y2), 14, Math.max(3, Math.abs(y2 - y1)));
    ctx.fillStyle = '#95a3bd'; ctx.font = '10px ui-monospace,monospace';
    ctx.fillText('D' + k.bucket_id, x - 7, H - 2);
  });
}
async function loadLHI() {
  try { const r = await fetch('/api/lhi/state'); drawLHIKLine(await r.json()); } catch (e) {}
}
async function lhiAct(kind, nextday) {
  try {
    const r = await fetch('/api/lhi/event?kind=' + kind + '&nextday=' + nextday, {method:'POST', headers:{'Content-Type':'application/json'}, body:'{}'});
    drawLHIKLine(await r.json());
  } catch (e) {}
}
loadLHI();
</script>`
