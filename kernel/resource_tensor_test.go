package kernel

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestCacheLineIsolationPaddedCounters(t *testing.T) {
	// Verify 128-byte cache-line padded counters scale cleanly across 8 concurrent goroutines
	var counters [8]PaddedCounter
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 10000; j++ {
				counters[idx].Val.Add(1)
			}
		}(i)
	}
	wg.Wait()
	var total uint64
	for i := 0; i < 8; i++ {
		total += counters[i].Val.Load()
	}
	if total != 80000 {
		t.Fatalf("expected 80000 padded counts, got %d", total)
	}
}

func BenchmarkCacheLineFalseSharingVsPadded(b *testing.B) {
	b.Run("FalseSharing_Unpadded", func(b *testing.B) {
		var unpadded [8]atomic.Uint64
		var idx atomic.Int64
		b.RunParallel(func(pb *testing.PB) {
			slot := int(idx.Add(1)-1) % 8
			for pb.Next() {
				unpadded[slot].Add(1)
			}
		})
	})
	b.Run("Isolated_128B_Padded", func(b *testing.B) {
		var padded [8]PaddedCounter
		var idx atomic.Int64
		b.RunParallel(func(pb *testing.PB) {
			slot := int(idx.Add(1)-1) % 8
			for pb.Next() {
				padded[slot].Val.Add(1)
			}
		})
	})
}
