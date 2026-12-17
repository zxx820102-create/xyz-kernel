package kernel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestABCoarseClockRepeatsBothArms(t *testing.T) {
	const tick = 15625 * time.Microsecond
	calls := 0
	// Quantize elapsed time on a simulated low-resolution host.
	run := func(shards, rounds int) (time.Duration, error) {
		calls++
		want := 4
		if calls%2 == 1 {
			want = 16
		}
		if shards != want || rounds != 1<<((calls-1)/2) {
			t.Fatalf("unpaired call %d: %d × %d", calls, shards, rounds)
		}
		elapsed := time.Duration(rounds) * 3 * time.Millisecond
		if shards == 4 {
			elapsed *= 2
		}
		return elapsed / tick * tick, nil
	}
	p, err := measureABPair(4, 16, true, run)
	t.Logf("tick=%v calls=%d pair=%+v", tick, calls, p)
	if err != nil || p.Rounds != 16 || p.BaselineNs != int64(tick*6) || p.CandidateNs != int64(tick*3) || !p.CandidateFirst {
		t.Fatalf("%+v err=%v", p, err)
	}
	_, err = measureABPair(4, 16, false, func(int, int) (time.Duration, error) { return 0, nil })
	if err == nil {
		t.Fatal("stopped clock passed")
	}
	bad := errors.New("aborted")
	_, err = measureABPair(4, 16, true, func(int, int) (time.Duration, error) { return 0, bad })
	if !errors.Is(err, bad) {
		t.Fatalf("missing error: %v", err)
	}
}

func TestABConservativeDecision(t *testing.T) {
	sample := func(n, wins int) ControlledABResult {
		r := ControlledABResult{OutputsMatch: true, BaselineShards: 4, CandidateShards: 16}
		for i := 0; i < n; i++ {
			p := ABPair{100000000, 100000000, 1, i%2 != 0}
			if i < wins {
				p.CandidateNs = 90000000
			}
			r.Pairs = append(r.Pairs, p)
		}
		return r
	}
	for _, tc := range []struct {
		n, wins int
		pass    bool
	}{{1, 1, false}, {10, 1, false}, {10, 8, false}, {10, 9, true}, {10, 10, true}} {
		r := sample(tc.n, tc.wins)
		r.decide()
		if r.Promoted != tc.pass {
			t.Errorf("case %+v: %+v", tc, r)
		}
	}
	r := sample(10, 9)
	r.Pairs[9].CandidateNs = 125000000
	r.decide()
	if r.Promoted || r.RejectReason != "PAIR_REGRESSION" {
		t.Error(r)
	}
	r = sample(10, 10)
	r.OutputsMatch = false
	r.decide()
	if r.Promoted || r.RejectReason != "ERR_AB_OUTPUT_MISMATCH" {
		t.Error(r)
	}
	r = sample(10, 10)
	r.Pairs[5].BaselineNs = 0
	r.decide()
	if r.Promoted || r.RejectReason != "INVALID_PAIR" {
		t.Error(r)
	}
}

func TestABMixedReadWritePairs(t *testing.T) {
	dir := t.TempDir()
	if _, err := RunControlledABEvolution(dir, 3, 16); err == nil {
		t.Fatal("invalid shard count")
	}
	r, err := RunControlledABEvolution(dir, 4, 16)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("measured=%+v", r)
	if len(r.Pairs) != abPairs || !r.OutputsMatch || r.BaselineNs <= 0 || r.CandidateNs <= 0 {
		t.Fatal(r)
	}
	for i, p := range r.Pairs {
		if p.CandidateFirst != (i%2 != 0) || p.BaselineNs < int64(abMinSample) || p.CandidateNs < int64(abMinSample) {
			t.Fatal(p)
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("benchmark artifacts %v err=%v", files, err)
	}
}

func TestABPrivateWorkDirectory(t *testing.T) {
	parent := t.TempDir()
	f := newFakeACL(t, sddlClean)
	if _, err := measureIsolatedStoreWorkload(parent, 2, 1); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range f.restricted {
		if c.path == parent {
			t.Fatal("changed caller's existing directory ACL")
		}
		if c.isDir && filepath.Dir(c.path) == parent && strings.HasPrefix(filepath.Base(c.path), "xyz-ab-") {
			found = true
		}
	}
	if !found {
		t.Fatal("no restriction on private work directory")
	}
}
