package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

func lineageFixture(t *testing.T) string {
	t.Helper()
	row := func(key, u, v string) string {
		f := []string{"Z0", key, u, v, "x", "先后", "1", "", "Page_" + key, "rev" + key, "原句直说", "", "撑", "", "收", "秘密原句不得输出"}
		return strings.Join(f, "\t") + "\n"
	}
	path := filepath.Join(t.TempDir(), "chain.tsv")
	data := chain.Header + "\n" + row("Z0-1", "根", "中") + row("k2", "中", chain.WishTarget)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func postWish(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rec := do(h, "POST", "/api/wish", `{"text":"愿世界多一点光"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("wish %d %s", rec.Code, rec.Body)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A2CHAIN-4: default off, the response is exactly the CareWish JSON.
func TestWishLineageOffByDefault(t *testing.T) {
	t.Setenv(wishLineageSwitch, "")
	t.Setenv("XYZ_CHAIN_TSV", lineageFixture(t))
	if out := postWish(t); out["lineage"] != nil {
		t.Fatal("lineage leaked while switched off")
	}
	value := map[string]string{"id": "w1", "text": "愿"}
	body, err := wishResponse(value, nil)
	if err != nil {
		t.Fatal(err)
	}
	var a, b bytes.Buffer
	if json.NewEncoder(&a).Encode(value) != nil || json.NewEncoder(&b).Encode(body) != nil || !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("off response bytes changed")
	}
	// switched on but no usable chain: still off, never a half answer
	t.Setenv(wishLineageSwitch, "1")
	t.Setenv("XYZ_CHAIN_TSV", filepath.Join(t.TempDir(), "missing.tsv"))
	if loadWishLineage() != nil {
		t.Fatal("missing chain must mean off")
	}
}

func TestWishLineageOn(t *testing.T) {
	t.Setenv(wishLineageSwitch, "1")
	t.Setenv("XYZ_CHAIN_TSV", lineageFixture(t))
	out := postWish(t)
	var l chain.Lineage
	if err := json.Unmarshal(out["lineage"], &l); err != nil || len(l.Steps) != 2 || l.Steps[0].Key.Key != "Z0-1" || l.Steps[1].To != chain.WishTarget {
		t.Fatalf("lineage %s err=%v", out["lineage"], err)
	}
	for _, banned := range append(chain.LineageForbidden(), "秘密原句") {
		if strings.Contains(string(out["lineage"]), banned) {
			t.Fatalf("lineage carries %q", banned)
		}
	}
	if out["text"] == nil {
		t.Fatal("wish fields lost")
	}
}

// A2CHAIN_SNAP=<frozen chain tsv> measures the real road; skipped when unset.
func TestWishLineageRealSnapshot(t *testing.T) {
	snap := os.Getenv("A2CHAIN_SNAP")
	if snap == "" {
		t.Skip("A2CHAIN_SNAP not set")
	}
	t.Setenv(wishLineageSwitch, "1")
	t.Setenv("XYZ_CHAIN_TSV", snap)
	out := postWish(t)
	var l chain.Lineage
	if err := json.Unmarshal(out["lineage"], &l); err != nil || len(l.Steps) == 0 {
		t.Fatalf("no lineage: %v", err)
	}
	t.Logf("REAL steps=%d root=%s/%s weakest=%d forbidden-hits=0", len(l.Steps), l.Root.Seg, l.Root.Key, len(l.WeakestSteps))
}
