package main

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestCrashDebrisIgnoredAndVaultStaysHealthy plants sudden-power-loss debris and
// verifies that stats, search and subsequent writes stay healthy because the
// product *ignores* the debris. This is not self-healing: xyz-memory has no code
// that cleans up stray debris; it simply never mistakes debris for a volume.
//
// Fixtures include the leftover the product itself really leaves on a crash:
// vault.go publish() calls os.MkdirTemp(dir, ".xyz-memory-*"), creates private/
// and writes private/sealed. A normal return cleans it with defer os.RemoveAll,
// but power loss between MkdirTemp and that defer leaves the staging directory
// in the vault dir, and nothing in the repo removes it. listVaultVolumes skips
// it: it is a directory, its name starts with "." (not "vol-"), and it does not
// end in ".xyze".
func TestCrashDebrisIgnoredAndVaultStaysHealthy(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}

	rows, err := parseDirectInput("text", "before-crash.md", []byte("断电之前写下的安心记忆"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}

	// Plant simulated sudden-power-loss debris in the vault directory.
	if err := os.WriteFile(filepath.Join(dir, ".vol-20261221T150000Z-partial.xyze.tmp"), []byte("half-written"), 0o600); err != nil { // antibody-ok: deliberate crash debris; the vault itself is written by ingestRecords
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".xyz-tmp-99999"), []byte{0x00, 0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "vol-stray-dir.xyze"), 0o700); err != nil {
		t.Fatal(err)
	}
	// The real crash leftover from vault.go publish(): .xyz-memory-XXXXXXXX/private/sealed.
	stage := plantCrashedPublishStage(t, dir)

	st, err := vaultStatsDir(dir, key)
	if err != nil || st.Total != 1 {
		t.Fatalf("stats after crash debris failed: total=%d err=%v", st.Total, err)
	}
	sr, err := searchVaultDir(dir, key, "安心记忆", "", 10)
	if err != nil || len(sr.Matches) != 1 {
		t.Fatalf("search after crash debris failed: matches=%d err=%v", len(sr.Matches), err)
	}

	// Subsequent write must still succeed cleanly.
	rows2, _ := parseDirectInput("text", "after-crash.md", []byte("断电重启后继续记录的新星光"))
	if _, err := ingestRecords(dir, key, rows2, maxRecords, true); err != nil {
		t.Fatalf("ingest after crash debris failed: %v", err)
	}
	st2, err := vaultStatsDir(dir, key)
	if err != nil || st2.Total != 2 {
		t.Fatalf("expected 2 records after recovery write, got %d (err=%v)", st2.Total, err)
	}

	// Honesty check: the product ignores this debris, it does not repair it.
	// If a future cleanup feature removes crashed stages, update this test and
	// the wording that says the vault ignores (not heals) crash debris.
	if info, err := os.Stat(stage); err != nil || !info.IsDir() {
		t.Fatalf("expected crashed publish stage to remain ignored on disk, stat err=%v", err)
	}
}

// plantCrashedPublishStage recreates the exact on-disk shape vault.go publish()
// leaves when the process dies mid-publish: os.MkdirTemp(dir, ".xyz-memory-*")
// creates ".xyz-memory-<random>", then MkdirPrivate creates "private" (0700) and
// the half-written sealed volume lives at "private/sealed".
func plantCrashedPublishStage(t *testing.T, dir string) string {
	t.Helper()
	stage, err := os.MkdirTemp(dir, ".xyz-memory-*")
	if err != nil {
		t.Fatalf("create crashed publish stage: %v", err)
	}
	if base := filepath.Base(stage); !strings.HasPrefix(base, ".xyz-memory-") {
		t.Fatalf("stage name %q does not match vault.go publish() prefix", base)
	}
	private := filepath.Join(stage, "private")
	if err := os.Mkdir(private, 0o700); err != nil {
		t.Fatalf("create stage private dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(private, "sealed"), []byte("half-written sealed volume"), 0o600); err != nil {
		t.Fatalf("write half-written sealed file: %v", err)
	}
	return stage
}

// TestConcurrentMultiWriterNoLoss verifies that 8 goroutines in one process
// sharing defaultVaultCache's mutex do not lose records or race. It does not
// cover two real OS processes (two windows), which is a separate scenario.
// The 8 messages are distinct, so this checks "no loss", not deduplication.
func TestConcurrentMultiWriterNoLoss(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}

	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := range writers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			msg := fmt.Sprintf("并发窗口 %d 写入的独立记忆条目-%02d", idx, idx)
			rows, err := parseDirectInput("text", fmt.Sprintf("w%d.md", idx), []byte(msg))
			if err != nil {
				errs <- err
				return
			}
			if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent ingest error: %v", err)
	}

	st, err := vaultStatsDir(dir, key)
	if err != nil || st.Total != writers {
		t.Fatalf("expected %d records after concurrent writes, got %d (err=%v)", writers, st.Total, err)
	}
}

// TestScale10KRecordsFastOfflineSearchAndRecencyOrder verifies that offline
// search over a 10,000-record encrypted vault ranks newer equal-score hits first
// and finishes within 10 seconds. The 10s bound is a loose ceiling (about 10x
// the observed ~0.95s under -race); its main job is the recency ordering check,
// not a tight speed guarantee.
func TestScale10KRecordsFastOfflineSearchAndRecencyOrder(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}

	const total = 10000
	bulk := make([]record, 0, total-2)
	for i := range total - 2 {
		bulk = append(bulk, makeRecord("text", fmt.Sprintf("%064x", i+1), fmt.Sprintf("p%d", i), "note",
			fmt.Sprintf("日常记录编号 %05d：今天保持平和与专注，继续稳步前行。", i)))
	}
	if _, err := ingestRecords(dir, key, bulk, 2500, false); err != nil {
		t.Fatalf("bulk ingest failed: %v", err)
	}

	// Write an older matching volume, then a newer matching volume with explicit timestamps.
	older := []record{makeRecord("text", fmt.Sprintf("%064x", total+1), "p-old", "note", "北极星导航笔记：旧版本记录")}
	newer := []record{makeRecord("text", fmt.Sprintf("%064x", total+2), "p-new", "note", "北极星导航笔记：新版本记录")}
	oldRaw, err := encodeRows(older)
	if err != nil {
		t.Fatal(err)
	}
	newRaw, err := encodeRows(newer)
	if err != nil {
		t.Fatal(err)
	}
	if err := seal(formatConflictFreeVolumeName(dir, oldRaw, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)), key, oldRaw); err != nil {
		t.Fatal(err)
	}
	if err := seal(formatConflictFreeVolumeName(dir, newRaw, time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)), key, newRaw); err != nil {
		t.Fatal(err)
	}

	// Warm cache once, then measure hot offline search across 10,000 encrypted records.
	st, err := vaultStatsDir(dir, key)
	if err != nil || st.Total != total {
		t.Fatalf("expected %d total records, got %d (err=%v)", total, st.Total, err)
	}

	start := time.Now()
	sr, err := searchVaultDir(dir, key, "北极星导航笔记", "", 10)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("10K search failed: %v", err)
	}
	if len(sr.Matches) < 2 {
		t.Fatalf("expected at least 2 matches, got %d", len(sr.Matches))
	}
	if sr.Matches[0].Text != "北极星导航笔记：新版本记录" || sr.Matches[1].Text != "北极星导航笔记：旧版本记录" {
		t.Fatalf("expected newer then older exact hits first, got #1=%q #2=%q", sr.Matches[0].Text, sr.Matches[1].Text)
	}
	if elapsed > 10*time.Second {
		t.Fatalf("10K hot search unexpectedly slow: %v", elapsed)
	}
	t.Logf("10K encrypted vault hot search completed in %v (newer ranked #1)", elapsed)
}
