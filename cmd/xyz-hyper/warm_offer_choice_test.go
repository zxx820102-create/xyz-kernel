package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func TestWarmConcurrentOfferChoice(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	h := selfApp(t, dir, &now)
	wish, token := localWish(t, h)
	for _, name := range []string{"甲", "乙"} {
		peer, err := core.OpenP2PCareNode(t.TempDir(), name)
		if err != nil {
			t.Fatal(err)
		}
		if peer.MergeRemoteState(core.CareNodeState{Wishes: map[string]core.CareWish{wish.ID: wish}}) != 1 {
			t.Fatal("missing wish")
		}
		if _, err := peer.OfferWarmHelp(wish.ID, name, "收到"+name+"的回应", ""); err != nil {
			t.Fatal(err)
		}
		snap, _ := peer.Snapshot()
		localPost(t, h, core.SyncPushPath, "", snap, 200)
	}
	h = selfApp(t, dir, &now)
	var state struct {
		Wishes []core.CareWish `json:"wishes"`
	}
	raw := warmRequest(t, h, "GET", "/api/state", "", 200)
	if err := json.Unmarshal([]byte(raw), &state); err != nil || len(state.Wishes) != 1 {
		t.Fatalf("missing state: %v", err)
	}
	o := state.Wishes[0].Offers()
	if len(o) != 2 || !strings.Contains(raw, `"other_offers":[`) {
		t.Fatalf("missing choice after restart: %v", o)
	}
	req := map[string]any{"wish_id": wish.ID, "gratitude": "谢谢"}
	localPost(t, h, "/api/confirm", token, req, 409)
	stale := o[1]
	stale.Message += " changed"
	req["choice"] = stale
	localPost(t, h, "/api/confirm", token, req, 409)
	req["choice"] = o[1]
	localPost(t, h, "/api/confirm", "", req, 403)
	rec := localPost(t, h, "/api/confirm", token, req, 200)
	var confirmed core.CareWish
	if json.Unmarshal(rec.Body.Bytes(), &confirmed) != nil || !confirmed.ReceiptVerified() || confirmed.OfferBy != o[1].By || confirmed.HelperName != o[1].Name || confirmed.OfferMessage != o[1].Message || len(confirmed.Offers()) != 1 {
		t.Fatal("did not sign exact selection")
	}
	req["choice"] = o[0]
	localPost(t, h, "/api/confirm", token, req, 409)
	for _, s := range []string{"w.other_offers", "confirmCare(w.id, o)", "gratitude:note.trim(), choice", "if (note === null) return;"} {
		if !strings.Contains(warmHumanAppHTML, s) {
			t.Errorf("missing UI binding %q", s)
		}
	}
}
