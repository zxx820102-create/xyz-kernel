package kernel

import (
	"path/filepath"
	"testing"
)

func TestNestedCowConflict(t *testing.T) {
	for _, tc := range []struct {
		name, original, now, proposed string
		conflict                      bool
	}{
		{"rewrite", "start", "changed", "proposal", true},
		{"remove-branch", "start", "changed", "", true},
		{"remove-root", "start", "", "proposal", true},
		{"same-write", "start", "changed", "changed", false},
		{"same-delete", "start", "", "", false},
		{"addition", "", "added", "proposal", true},
		{"unrelated", "start", "start", "proposal", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := NewBaseCoWLayer("root", NewContentBlobStore())
			if tc.original != "" {
				root.Write("doc", []byte(tc.original))
			}
			base := root.ForkZeroCopy("branch", "baseAuthor")
			a, b := base.ForkZeroCopy("a", "A"), base.ForkZeroCopy("b", "B")
			change := func(l *CoWLayer, s string) {
				if s == "" {
					l.DeleteWhiteout("doc")
				} else {
					l.Write("doc", []byte(s))
				}
			}
			change(root, tc.now)
			change(a, tc.proposed)
			b.Write("untouched", []byte("ok"))
			result := MergeParallelBranches(base, a, b, "judge")
			got, _, _ := base.Read("doc")
			_, _, other := base.Read("untouched")
			if tc.conflict {
				if result.Merged || len(result.ConflictPaths) != 1 || result.ConflictPaths[0] != "doc" || string(got) != tc.now || other {
					t.Fatalf("lost update or partial write: %+v new=%q other=%t", result, got, other)
				}
			} else if !result.Merged || string(got) != tc.proposed || !other {
				t.Fatalf("unexpected conflict: %+v new=%q", result, got)
			}
		})
	}
}

func TestNestedCowMaskedParent(t *testing.T) {
	root := NewBaseCoWLayer("root", NewContentBlobStore())
	root.Write("doc", []byte("v1"))
	base := root.ForkZeroCopy("base", "owner")
	base.DeleteWhiteout("doc")
	a, b := base.ForkZeroCopy("a", "A"), base.ForkZeroCopy("b", "B")
	root.Write("doc", []byte("v2"))
	a.Write("doc", []byte("new"))
	if result := MergeParallelBranches(base, a, b, "judge"); !result.Merged {
		t.Fatalf("hidden edit must not cause conflict: %+v", result)
	}
}

func TestNestedCowImportedBaseline(t *testing.T) {
	root := NewBaseCoWLayer("root", NewContentBlobStore())
	root.Write("doc", []byte("v1"))
	base := root.ForkZeroCopy("base", "owner")
	a, b := base.ForkZeroCopy("a", "A"), base.ForkZeroCopy("b", "B")
	path := filepath.Join(t.TempDir(), "ok.xyz")
	all := []*CoWLayer{root, base, a, b}
	if _, err := ExportCoWToCapsule(path, all, root.Store); err != nil {
		t.Fatal(err)
	}
	_, _, layers, err := ImportAndVerifyCapsule(path)
	if err != nil {
		t.Fatal(err)
	}
	layers["root"].Write("doc", []byte("v2"))
	layers["a"].DeleteWhiteout("doc")
	if got := MergeParallelBranches(layers["base"], layers["a"], layers["b"], "judge"); got.Merged {
		t.Error("imported update lost")
	}
	root.Write("doc", []byte("v2"))
	a.Write("doc", []byte("child"))
	if _, err := ExportCoWToCapsule(path, all, root.Store); err == nil {
		t.Error("stale child changes silently exported without fork history")
	}
	_, _, prior, err := ImportAndVerifyCapsule(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, _ := prior["root"].Read("doc"); string(got) != "v1" {
		t.Error("last clean capsule not preserved")
	}
}

func TestCowMergeCompetingWriters(t *testing.T) {
	base := NewBaseCoWLayer("base", NewContentBlobStore())
	a, b := base.ForkZeroCopy("a", "A"), base.ForkZeroCopy("b", "B")
	c, d := base.ForkZeroCopy("c", "C"), base.ForkZeroCopy("d", "D")
	a.Write("doc", []byte("vA"))
	c.Write("doc", []byte("vC"))
	result := make(chan bool, 2)
	go func() { result <- MergeParallelBranches(base, a, b, "judge").Merged }()
	go func() { result <- MergeParallelBranches(base, c, d, "judge").Merged }()
	if (<-result) == (<-result) {
		t.Fatal("need one winner and one conflict")
	}
}

func TestCowMergeRequiresDirectSiblings(t *testing.T) {
	root := NewBaseCoWLayer("root", NewContentBlobStore())
	a, b := root.ForkZeroCopy("a", "A"), root.ForkZeroCopy("b", "B")
	for _, other := range []*CoWLayer{a, root, b.ForkZeroCopy("nested", "C"), nil} {
		if got := MergeParallelBranches(root, a, other, "judge"); got.Merged || got.RejectReason != "ERR_MERGE_REQUIRES_DIRECT_SIBLINGS" {
			t.Fatalf("invalid merge: %+v", got)
		}
	}
}
