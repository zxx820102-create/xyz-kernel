package main

import "testing"

// A batch import that adds a time to a stored sentence still never brings a
// forgotten one back: the forgotten ID is blocked, the other is enriched.
func TestBatchEnrichesStoredButStillBlocksForgotten(t *testing.T) {
	f := newForgetFixture(t)
	f.forgetID(t, f.rows[1]["id"])
	timed := make([]record, 0, 3)
	for _, r := range f.rows {
		c := make(record, len(r)+1)
		for k, v := range r {
			c[k] = v
		}
		c["time"] = "2026-01-01T00:00:00Z"
		timed = append(timed, c)
	}
	res, err := ingestRecords(f.dir, f.key, timed, maxRecords, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Blocked != 1 || res.Enriched != 2 || res.Added != 0 || res.Skipped != 1 || len(res.Resaved) != 0 {
		t.Fatalf("want blocked=1 enriched=2 added=0 skipped=1, got %+v", res)
	}
	if !f.receiptFound(t, f.rows[1]["id"]) {
		t.Fatal("a batch import took the deletion receipt back")
	}
	if f.readsText(t, "cobaltmemoryforgetmarker") {
		t.Fatal("the forgotten sentence reads again")
	}
	snap, err := defaultVaultCache.snapshot(f.dir, f.key)
	if err != nil || snap.byID[f.rows[0]["id"]]["time"] != "2026-01-01T00:00:00Z" {
		t.Fatalf("time was not added: %v", err)
	}
}
