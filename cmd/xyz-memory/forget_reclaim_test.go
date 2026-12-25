package main

import (
	"os"
	"path/filepath"
	"testing"
)

func singleVolumeVault(t *testing.T) forgetFixture {
	t.Helper()
	kp, dir, _, err := prepareStartPaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(kp)
	if err != nil {
		t.Fatal(err)
	}
	rows := []record{makeRecord("text", hash, "only", "note", "虚构样例：慢慢来，比较快。")}
	if added, _, n, err := ingestRecordsToDir(dir, key, rows, 3); err != nil || n != 1 || added != 1 {
		t.Fatalf("seed: %d/%d %v", added, n, err)
	}
	return forgetFixture{kp, dir, key, rows}
}

func checkNoVolumes(t *testing.T, f forgetFixture) {
	t.Helper()
	paths, err := listVaultVolumes(f.dir)
	if err != nil || len(paths) != 0 {
		t.Fatalf("empty volume left behind: %v %v", paths, err)
	}
	if _, err := os.Lstat(filepath.Join(f.dir, ".xyz-forget")); !os.IsNotExist(err) {
		t.Fatal("stage left behind")
	}
	if st, err := vaultStatsDir(f.dir, f.key); err != nil || st.Total != 0 || st.Volumes != 0 {
		t.Fatalf("stats after emptying: %+v %v", st, err)
	}
}

// Forgetting the last record of a volume retires the whole volume file on the
// same staged, hash-checked rename path; it never leaves a 0-record volume.
func TestForgetReclaimsEmptyVolume(t *testing.T) {
	f := singleVolumeVault(t)
	if n, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err != nil || n != 1 {
		t.Fatalf("forget: %d %v", n, err)
	}
	checkNoVolumes(t, f)
	f.rows = append(f.rows, f.rows[0])
	f.checkReceipt(t)
	if n, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err != nil || n != 0 {
		t.Fatalf("repeat: %d %v", n, err)
	}
}

func TestForgetReclaimsEmptyVolumeAfterInterruption(t *testing.T) {
	for _, receipt := range []bool{true, false} {
		for steps := 0; steps <= 2; steps++ {
			f := singleVolumeVault(t)
			id := f.rows[0]["id"]
			stage := filepath.Join(f.dir, ".xyz-forget")
			if err := os.Mkdir(stage, 0o700); err != nil {
				t.Fatal(err)
			}
			paths, _, err := stageForget(f.dir, stage, f.key, id)
			if err != nil || len(paths) != 1 {
				t.Fatalf("stage: %v %v", paths, err)
			}
			if receipt {
				if err := stageForgetReceipt(f.dir, stage, f.key, id); err != nil {
					t.Fatal(err)
				}
				paths = append(paths, filepath.Join(f.dir, forgetReceiptFile))
			}
			moves, err := prepareForgetPlan(stage, f.key, paths)
			if err != nil || moves[0].After != "" {
				t.Fatalf("want a retire move first: %+v %v", moves, err)
			}
			for _, m := range moves[:min(steps, len(moves))] {
				if err := publishForgetMove(f.dir, stage, m); err != nil {
					t.Fatalf("receipt=%v step: %v", receipt, err)
				}
			}
			if _, err := forgetRecord(f.dir, f.key, id, forgetOptions{noReceipt: !receipt}); err != nil {
				t.Fatalf("receipt=%v steps=%d resume: %v", receipt, steps, err)
			}
			checkNoVolumes(t, f)
		}
	}
}

// A 0-record volume left by an older version is swept up by the next forget.
func TestForgetSweepsLeftoverEmptyVolume(t *testing.T) {
	f := singleVolumeVault(t)
	f.extraVolume(t, "0-leftover")
	if n, err := forgetRecord(f.dir, f.key, f.rows[0]["id"]); err != nil || n != 1 {
		t.Fatalf("forget: %d %v", n, err)
	}
	checkNoVolumes(t, f)
}
