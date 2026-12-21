package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readRawVolumes decodes every live volume file as it is on disk, with no
// forgotten-record filtering, so a record hiding in a rewritten file shows.
func readRawVolumes(t *testing.T, f forgetFixture) map[string][]record {
	t.Helper()
	out := map[string][]record{}
	for _, p := range f.volumes(t) {
		raw, err := openMemory(p, f.key)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(p)] = rows
	}
	return out
}

// An old copy of a volume is put back after forget A. Forgetting a different
// record B that sits in that copy rewrites and reseals the copy; A is hidden
// there, but a rewrite that carried A over would make a new file whose
// fingerprint is on no list, so A would read again. The rewrite must take
// every hidden ID out of the file it rewrites. Probes of this kind run one
// after another, never in parallel: a concurrent run can hide the bug.
func TestForgetRewriteOfOldCopyDropsHiddenRecords(t *testing.T) {
	for _, noReceipt := range []bool{false, true} {
		f := newForgetFixture(t)
		a, b := f.rows[1], f.rows[2]
		old, err := os.ReadFile(f.volumes(t)[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := forgetRecord(f.dir, f.key, a["id"]); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.dir, "vol-20991231T000000Z-0badf00d.xyze"), old, 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := vaultStatsDir(f.dir, f.key); err != nil || s.Total != 2 || len(s.StaleVolumes) != 1 {
			t.Fatalf("noReceipt=%v the old copy should be hidden and named: %+v %v", noReceipt, s, err)
		}
		// The owner does not clear A first; they forget B.
		if _, err := forgetRecord(f.dir, f.key, b["id"], forgetOptions{noReceipt: noReceipt}); err != nil {
			t.Fatal(err)
		}
		for name, rows := range readRawVolumes(t, f) {
			for _, r := range rows {
				if r["id"] == a["id"] || r["id"] == b["id"] {
					t.Fatalf("noReceipt=%v %s still holds a forgotten record: %v", noReceipt, name, r["text"])
				}
			}
		}
		for _, marker := range []string{a["text"], b["text"]} {
			if res, err := searchVaultDir(f.dir, f.key, marker, "", 50); err != nil || len(res.Matches) != 0 {
				t.Fatalf("noReceipt=%v search brings back %q: %+v %v", noReceipt, marker, res.Matches, err)
			}
			if strings.Contains(mcpSearchText(t, f, marker), marker) {
				t.Fatalf("noReceipt=%v mcp search hands %q to the AI", noReceipt, marker)
			}
		}
		if res, err := searchVaultDir(f.dir, f.key, "violet", "", 50); err != nil || len(res.Matches) != 1 {
			t.Fatalf("noReceipt=%v the kept record must stay readable: %+v %v", noReceipt, res.Matches, err)
		}
	}
}
