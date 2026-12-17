package kernel

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLSMMmapMultiSegmentConcurrentCompactionAndForgetting(t *testing.T) {
	eng, err := OpenLSMMmapEngine(t.TempDir())
	if err != nil {
		t.Fatalf("open lsm: %v", err)
	}
	defer eng.Close()

	// 1. Write 3 separate batches and flush into 3 independent SHA-256-verified mmap segments
	var allKeys []string
	for seg := 0; seg < 3; seg++ {
		for i := 0; i < 2000; i++ {
			k := fmt.Sprintf("seg%d_wish_%04d", seg, i)
			eng.Put(k)
			allKeys = append(allKeys, k)
		}
		if _, err := eng.FlushSegment(); err != nil {
			t.Fatalf("flush seg %d: %v", seg, err)
		}
	}
	if eng.SegmentCount() != 3 {
		t.Fatalf("want 3 active mmap segments, got %d", eng.SegmentCount())
	}

	// 2. Permanently forget a key from segment 0 -> must vanish immediately before compaction
	eng.Forget("seg0_wish_0042")
	if _, ok := eng.Get("seg0_wish_0042"); ok {
		t.Fatalf("forgotten key still visible before compaction!")
	}

	// 3. Launch 4 concurrent lock-free readers WHILE compaction merges 3 segments -> 1 segment!
	var stop atomic.Bool
	var reads atomic.Uint64
	var wg sync.WaitGroup
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				if _, ok := eng.Get("seg2_wish_1999"); !ok {
					t.Errorf("live key disappeared during live compaction!")
					return
				}
				if _, ok := eng.Get("seg0_wish_0042"); ok {
					t.Errorf("forgotten key resurrected during live compaction!")
					return
				}
				reads.Add(2)
			}
		}()
	}

	tComp := time.Now()
	_, survivors, err := eng.CompactAll(allKeys)
	compDur := time.Since(tComp)
	stop.Store(true)
	wg.Wait()

	if err != nil {
		t.Fatalf("compact failed: %v", err)
	}
	if eng.SegmentCount() != 1 {
		t.Fatalf("after compaction want 1 unified mmap segment, got %d", eng.SegmentCount())
	}
	if survivors != len(allKeys)-1 {
		t.Fatalf("want %d survivors (1 forgotten purged), got %d", len(allKeys)-1, survivors)
	}

	// 4. Verify forgotten key stays physically purged after compaction & measure post-compaction ns lookup
	if _, ok := eng.Get("seg0_wish_0042"); ok {
		t.Fatalf("CRITICAL: forgotten key survived physical compaction!")
	}
	const q = 50000
	t0 := time.Now()
	for i := 0; i < q; i++ {
		if _, ok := eng.Get("seg2_wish_1999"); !ok {
			t.Fatalf("post-compaction lookup failed")
		}
	}
	nsPerRead := float64(time.Since(t0).Nanoseconds()) / float64(q)
	t.Logf("LSM+MMAP COMPACTION: 3 segs -> 1 seg (%d survivors, 1 physically purged) in %v | concurrent lock-free reads=%d | post-compact lookup=%.1fns",
		survivors, compDur, reads.Load(), nsPerRead)
}
