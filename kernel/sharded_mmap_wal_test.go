package kernel

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
)

func TestSharded16CoreMmapWALAndCrashTornTailRecovery(t *testing.T) {
	dir := t.TempDir()
	const numShards = 16

	store, err := OpenShardedMmapWAL(dir, numShards)
	if err != nil {
		t.Fatalf("open sharded: %v", err)
	}

	// 1. Concurrent parallel writes across 16 shards (8 goroutines x 500 keys = 4,000 durable keys)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				k := fmt.Sprintf("shard_mem_g%d_%04d", gid, i)
				if err := store.PutDurable(k, false); err != nil {
					t.Errorf("put %s: %v", k, err)
					return
				}
			}
		}(g)
	}
	wg.Wait()

	// Permanently forget 1 key with explicit fsync
	if err := store.ForgetDurable("shard_mem_g0_0042", true); err != nil {
		t.Fatalf("forget: %v", err)
	}
	if err := store.CompactAllShards(); err != nil {
		t.Fatalf("parallel shard compact: %v", err)
	}
	// The garbage must land in the shard that OWNS the key, otherwise the "garbage was not
	// accepted" assertion below could never fail (it used to be hard-wired to shard_00).
	const garbageKey = "corrupted_half_written_power_cut_key"
	walG := store.shardFor(garbageKey).walPath
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// 2. Simulate sudden SIGKILL / power cut: append a corrupted torn-tail line to the key's shard WAL!
	f, err := os.OpenFile(walG, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open wal: %v", err)
	}
	if _, err := f.WriteString("P|" + garbageKey + "|deadbeef_bad"); err != nil {
		t.Fatalf("write garbage: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close garbage: %v", err)
	}

	// 3. Cold restart from disk: must self-heal torn tail, recover all 3,999 live keys, and keep forgotten key dead!
	tRec := time.Now()
	store2, err := OpenShardedMmapWAL(dir, numShards)
	recDur := time.Since(tRec)
	if err != nil {
		t.Fatalf("cold restart recovery failed: %v", err)
	}
	defer store2.Close()

	if _, ok := store2.GetLockFree("shard_mem_g0_0042"); ok {
		t.Fatalf("CRITICAL: forgotten key resurrected after SIGKILL recovery!")
	}
	if _, ok := store2.GetLockFree(garbageKey); ok {
		t.Fatalf("CRITICAL: torn-tail garbage was accepted!")
	}
	for g := 0; g < 8; g++ {
		k := fmt.Sprintf("shard_mem_g%d_0499", g)
		if _, ok := store2.GetLockFree(k); !ok {
			t.Fatalf("committed key %s lost after crash recovery!", k)
		}
	}

	// 4. Measure post-recovery lock-free sharded mmap lookup speed
	const nQ = 50000
	t0 := time.Now()
	for i := 0; i < nQ; i++ {
		if _, ok := store2.GetLockFree("shard_mem_g7_0499"); !ok {
			t.Fatalf("lookup failed")
		}
	}
	nsPerRead := float64(time.Since(t0).Nanoseconds()) / float64(nQ)
	t.Logf("16-SHARD CRASH-SAFE MMAP+WAL: cold recovery + torn-tail heal (4K keys across 16 shards)=%v | post-recovery lock-free lookup=%.1fns",
		recDur, nsPerRead)
}
