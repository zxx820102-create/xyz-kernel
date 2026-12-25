package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// volumeHolding returns the vault volume that holds id.
func (f forgetFixture) volumeHolding(t *testing.T, id string) string {
	t.Helper()
	for _, p := range f.volumes(t) {
		raw, err := openMemory(p, f.key)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), id) {
			return p
		}
	}
	t.Fatal("no volume holds the record")
	return ""
}

// The same sentence typed with a trailing space has the same ID but a different
// source hash. Saving it again must not leave two different records under one
// ID once the old copy is visible again: that would lock the whole vault.
func TestRememberBackWithDifferentSpacingDoesNotLockVault(t *testing.T) {
	f := newForgetFixture(t)
	id, _, _ := f.remember(t, rememberedText)
	old, err := os.ReadFile(f.volumeHolding(t, id))
	if err != nil {
		t.Fatal(err)
	}
	f.forgetID(t, id)
	if err := os.WriteFile(filepath.Join(f.dir, "vol-restored.xyze"), old, 0o600); err != nil {
		t.Fatal(err)
	}
	if f.readsText(t, rememberedText) {
		t.Fatal("the restored copy reads")
	}
	if again, _, _ := f.remember(t, rememberedText+" "); again != id {
		t.Fatal("expected the same ID")
	}
	if st, err := vaultStatsDir(f.dir, f.key); err != nil || st.Total != 4 || !f.readsText(t, rememberedText) {
		t.Fatalf("vault locked or sentence missing: records=%d %v", st.Total, err)
	}
	f.forgetID(t, f.rows[0]["id"]) // forget still works
}

// Hidden copies that disagree with each other would lock the vault the moment
// the receipt row goes: nothing is saved, nothing changes, the vault stays readable.
func TestRememberBackRefusesWhenOldCopiesDisagree(t *testing.T) {
	f := newForgetFixture(t)
	id, _, _ := f.remember(t, rememberedText)
	src := f.volumeHolding(t, id)
	raw, err := openMemory(src, f.key)
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := decode(raw)
	// A different hash or saved time alone is no disagreement (the merge rule
	// keeps the first hash and the earlier time); two different conversations are.
	first, other := maps.Clone(rows[0]), maps.Clone(rows[0])
	first["conv"], other["conv"] = strings.Repeat("a", 16), strings.Repeat("b", 16)
	f.forgetID(t, id)
	f.extraVolume(t, "restored-a", first)
	f.extraVolume(t, "restored-b", other)
	before := forgetFiles(t, f.dir)
	err = run([]string{"remember", rememberedText, "--key", f.keyPath, "--dir", f.dir}, nil, new(strings.Builder), false, false)
	if err == nil {
		t.Fatal("saved over two disagreeing copies")
	}
	if len(forgetFiles(t, f.dir)) != len(before) || !f.receiptFound(t, id) {
		t.Fatal("a refused remember changed the vault")
	}
	if _, err := vaultStatsDir(f.dir, f.key); err != nil {
		t.Fatalf("vault locked: %v", err)
	}
}
