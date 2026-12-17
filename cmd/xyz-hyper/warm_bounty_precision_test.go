package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWarmBountyLoadOldAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bounties.json")
	legacy := `{"Balances":{"我":0.30000000000000004},"Bounties":{}}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := loadWarmBounties(path)
	if err != nil || len(b.Bounties) != 0 {
		t.Fatal("empty existing ledger reseeded", err)
	}
	bt, err := b.PostBounty("我", "帮忙", .1, 1, 2, 0)
	if err != nil || b.Balances["我"] != .2 {
		t.Fatal(err, b.Balances)
	}
	for _, id := range []string{"a", "b", "c"} {
		if err := b.SubmitWork(bt.ID, id, "ok", 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := saveWarmJSON(path, b); err != nil {
		t.Fatal(err)
	}
	restored, err := loadWarmBounties(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restored.ResolveExpired(bt.ID, 3); err != nil {
		t.Fatal(err)
	}
	if err := saveWarmJSON(path, restored); err != nil {
		t.Fatal(err)
	}
	final, err := loadWarmBounties(path)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := final.ResolveExpired(bt.ID, 4); err != nil || status != "settled" {
		t.Fatal(status, err)
	}
	if final.Balances["a"] != .0334 || final.Balances["b"] != .0333 || final.Balances["c"] != .0333 || final.Balances["我"] != .2 {
		t.Fatal(final.Balances)
	}
}

func TestWarmBountyLegacyPrecisionNeverQuarantined(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bounties.json")
	legacy := `{"Balances":{"a":0.3333333333333333},"Bounties":{}}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadWarmBounties(path); err == nil {
		t.Fatal("silently rounded a non-integral unit")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != legacy {
		t.Fatalf("original was changed: %s %v", got, err)
	}
}

func TestWarmBountyHandlerRestarts(t *testing.T) {
	dir := t.TempDir()
	h, err := newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	warmRequest(t, h, "POST", "/api/bounty/post", `{"title":"exact","amount":0.0001}`, 200)
	warmRequest(t, h, "POST", "/api/bounty/post", `{"title":"too small","amount":0.00001}`, 400)
	h, err = newWarmHumanAppHandler(dir)
	if err != nil {
		t.Fatal(err)
	}
	if bal := warmState(t, h)["my_credits"]; bal != 69.9999 {
		t.Fatal(bal)
	}
}
