package kernel

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMmapZeroCopyPersistentIndexColdStartAndTamperSafety(t *testing.T) {
	dir := t.TempDir()
	idxPath := filepath.Join(dir, "corpus_100k.midx")

	const nTokens = 100000
	tokens := make([]string, nTokens)
	for i := 0; i < nTokens; i++ {
		tokens[i] = fmt.Sprintf("wish_key_%06d", i)
	}
	tokens[99999] = "interstellar_healing_anchor"

	if err := BuildMmapIndexFile(idxPath, tokens); err != nil {
		t.Fatalf("build mmap index: %v", err)
	}

	// 1. Measure zero-copy cold-start mmap open (fast-path without full body hash vs verified full hash)
	tOpenFast := time.Now()
	idxFast, err := OpenMmapIndex(idxPath, false)
	openFastDur := time.Since(tOpenFast)
	if err != nil {
		t.Fatalf("open fast: %v", err)
	}
	defer idxFast.Close()

	tOpenVer := time.Now()
	idxVer, err := OpenMmapIndex(idxPath, true)
	openVerDur := time.Since(tOpenVer)
	if err != nil {
		t.Fatalf("open verified: %v", err)
	}
	defer idxVer.Close()

	// 2. Measure nanosecond O(1) hit & Bloom-rejected miss directly on mmap pages
	const queries = 100000
	tHit := time.Now()
	var lastDoc, lastCnt uint32
	for i := 0; i < queries; i++ {
		d, c, ok := idxFast.LookupZeroCopy("interstellar_healing_anchor")
		if !ok {
			t.Fatalf("missing anchor token")
		}
		lastDoc, lastCnt = d, c
	}
	nsHit := float64(time.Since(tHit).Nanoseconds()) / float64(queries)
	if lastDoc != 99999 || lastCnt != 1 {
		t.Fatalf("unexpected doc/cnt: %d/%d", lastDoc, lastCnt)
	}

	tMiss := time.Now()
	for i := 0; i < queries; i++ {
		if _, _, ok := idxFast.LookupZeroCopy("nonexistent_alien_key_99999"); ok {
			t.Fatalf("unexpected hit on absent key")
		}
	}
	nsMiss := float64(time.Since(tMiss).Nanoseconds()) / float64(queries)

	t.Logf("MMAP ZERO-COPY (100K persisted entries): ColdStart(mmap)=%v | ColdStart(SHA256-verified)=%v | LookupHit=%.1fns | BloomMiss=%.1fns",
		openFastDur, openVerDur, nsHit, nsMiss)

	// 3. Fail-closed tamper test: flip 1 bit in the persisted binary file -> OpenMmapIndex(verify=true) MUST reject!
	raw, err := os.ReadFile(idxPath)
	if err != nil {
		t.Fatalf("read raw: %v", err)
	}
	raw[mmapTableOffset+5] ^= 0x01
	tamperedPath := filepath.Join(dir, "tampered.midx")
	if err := os.WriteFile(tamperedPath, raw, 0o644); err != nil {
		t.Fatalf("write tampered: %v", err)
	}
	if _, err := OpenMmapIndex(tamperedPath, true); err == nil {
		t.Fatalf("CRITICAL: 1-bit tampered mmap index was NOT rejected!")
	}
}
