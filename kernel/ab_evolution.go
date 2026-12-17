package kernel

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sort"
	"time"
)

// A pair contains total measured times for identical workloads. A round
// writes 16 public values (including overwrites) and checks 64 reads.
// Setup and teardown are outside the timed region.
type ABPair struct {
	BaselineNs, CandidateNs int64
	Rounds                  int
	CandidateFirst          bool
}

// Promoted is a local benchmark verdict only. No configuration is installed.
// Top-level times are median ns per round. Pairs preserve the raw evidence.
type ControlledABResult struct {
	BaselineCacheCap                int // Deprecated: actually the requested shard count.
	CandidateCacheCap               int // Deprecated: actually the requested shard count.
	BaselineShards, CandidateShards int
	BaselineNs, CandidateNs         int64
	OutputsMatch                    bool
	Promoted                        bool
	RejectReason                    string
	Pairs                           []ABPair
	Wins                            int
}

const (
	abPairs     = 10
	abMinSample = 20 * time.Millisecond
	abMaxRounds = 128
)

// RunControlledABEvolution compares isolated stores in balanced AB/BA order.
// The workload is serial, in-process and synthetic. It cannot establish
// restart durability, concurrent scaling or a fleet-wide speedup.
func RunControlledABEvolution(dir string, baselineShards, candidateShards int) (ControlledABResult, error) {
	res := ControlledABResult{BaselineCacheCap: baselineShards, CandidateCacheCap: candidateShards,
		BaselineShards: baselineShards, CandidateShards: candidateShards}
	for _, n := range []int{baselineShards, candidateShards} {
		if n <= 0 || n&(n-1) != 0 {
			res.RejectReason = "ERR_SHARD_COUNT_MUST_BE_POW2"
			return res, errors.New(res.RejectReason)
		}
	}
	if baselineShards == candidateShards {
		res.RejectReason = "NO_PARAMETER_CHANGE"
		return res, nil
	}
	if err := MkdirPrivate(dir); err != nil {
		return res, err
	}
	run := func(shards, rounds int) (time.Duration, error) {
		return measureIsolatedStoreWorkload(dir, shards, rounds)
	}
	for i := 0; i < abPairs; i++ {
		pair, err := measureABPair(baselineShards, candidateShards, i%2 != 0, run)
		if err != nil {
			res.RejectReason = err.Error()
			return res, err
		}
		res.Pairs = append(res.Pairs, pair)
	}
	res.OutputsMatch = true // Both arms checked every read against the same oracle.
	res.decide()
	return res, nil
}

// Retry BOTH arms from fresh stores with the same doubled work when
// either reading is too short, including zero ticks on coarse clocks.
func measureABPair(a, b int, reverse bool, run func(int, int) (time.Duration, error)) (ABPair, error) {
	if reverse {
		a, b = b, a
	}
	for n := 1; n <= abMaxRounds; n *= 2 {
		first, err := run(a, n)
		if err != nil {
			return ABPair{}, err
		}
		second, err := run(b, n)
		if err != nil {
			return ABPair{}, err
		}
		if first < abMinSample || second < abMinSample {
			continue
		}
		if reverse {
			first, second = second, first
		}
		return ABPair{first.Nanoseconds(), second.Nanoseconds(), n, reverse}, nil
	}
	return ABPair{}, errors.New("ERR_AB_INSUFFICIENT_CLOCK_RESOLUTION")
}

// This conservative screening rule is not a significance test. Require a
// material improvement in at least nine of ten pairs and both medians,
// with no pair showing more than a 20% slowdown.
func (r *ControlledABResult) decide() {
	r.Promoted = false
	r.Wins = 0
	if !r.OutputsMatch {
		r.RejectReason = "ERR_AB_OUTPUT_MISMATCH"
		return
	}
	if len(r.Pairs) != abPairs {
		r.RejectReason = "INSUFFICIENT_PAIRS"
		return
	}
	var a, b []int64
	regressed := false
	for _, p := range r.Pairs {
		if p.Rounds <= 0 || p.Rounds > abMaxRounds || p.BaselineNs < int64(abMinSample) || p.CandidateNs < int64(abMinSample) {
			r.RejectReason = "INVALID_PAIR"
			return
		}
		a = append(a, p.BaselineNs/int64(p.Rounds))
		b = append(b, p.CandidateNs/int64(p.Rounds))
		ratio := float64(p.CandidateNs) / float64(p.BaselineNs)
		if ratio <= 0.95 {
			r.Wins++
		}
		if ratio > 1.20 {
			regressed = true
		}
	}
	r.BaselineNs = medianRoundNs(a)
	r.CandidateNs = medianRoundNs(b)
	switch {
	case regressed:
		r.RejectReason = "PAIR_REGRESSION"
	case r.Wins < 9 || float64(r.CandidateNs)/float64(r.BaselineNs) > 0.95:
		r.RejectReason = "INSUFFICIENT_PAIRED_GAIN"
	default:
		r.Promoted = true
		r.RejectReason = ""
	}
}

func medianRoundNs(values []int64) int64 {
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	i := len(values) / 2
	return values[i-1] + (values[i]-values[i-1])/2
}

func measureIsolatedStoreWorkload(parent string, shards, rounds int) (duration time.Duration, err error) {
	dir, err := os.MkdirTemp(parent, "xyz-ab-*")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	securePrivate(dir, true) // The caller may have provided a shared parent directory.
	st, err := OpenUnifiedUltimateStore(dir, shards, nil)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if len(st.sharded.shards) != shards {
		return 0, errors.New("ERR_AB_UNAPPLIED_SHARDS")
	}
	const keys = 8
	var names [keys]string
	for i := range names {
		names[i] = fmt.Sprintf("ab/k-%03d", i)
	}
	values := make([][]byte, rounds*2*keys)
	for i := range values {
		values[i] = []byte(fmt.Sprintf("revision-%06d-xyz-sovereign-memory", i))
	}
	start := time.Now()
	for index, value := range values {
		slot := index % keys
		if _, err := st.PutPublic(names[slot], value); err != nil {
			return 0, err
		}
		for j := 0; j < 4; j++ {
			idx := index - j
			if idx < 0 {
				idx = index
			}
			got, _, ok := st.GetPublic(names[idx%keys])
			if !ok || !bytes.Equal(got, values[idx]) {
				return 0, fmt.Errorf("ERR_AB_OUTPUT_MISMATCH at write %d read %d", index, j)
			}
		}
	}
	return time.Since(start), nil
}
