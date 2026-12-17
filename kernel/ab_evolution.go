package kernel

import (
	"bytes"
	"fmt"
	"path/filepath"
	"time"
)

// ControlledABResult captures a real, isolated before/after A/B measurement of a reversible
// parameter change (never promoting based on formula score alone).
type ControlledABResult struct {
	BaselineCacheCap  int
	CandidateCacheCap int
	BaselineNs        int64
	CandidateNs       int64
	OutputsMatch      bool
	Promoted          bool
	RejectReason      string
}

// RunControlledABEvolution runs the exact same read/write workload on two isolated stores
// (baseline vs candidate with an actually applied shard count), checks bit-for-bit output
// equality, and promotes ONLY if real measured latency improves with zero correctness mismatch.
func RunControlledABEvolution(dir string, baselineShards, candidateShards int) (ControlledABResult, error) {
	res := ControlledABResult{
		BaselineCacheCap:  baselineShards,
		CandidateCacheCap: candidateShards,
	}
	if baselineShards <= 0 || candidateShards <= 0 {
		res.RejectReason = "ERR_INVALID_CACHE_CAP"
		return res, fmt.Errorf("%s", res.RejectReason)
	}
	var key [32]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	baseOut, baseNs, err := measureIsolatedStoreWorkload(filepath.Join(dir, "ab-base"), baselineShards, &key)
	if err != nil {
		return res, err
	}
	candOut, candNs, err := measureIsolatedStoreWorkload(filepath.Join(dir, "ab-cand"), candidateShards, &key)
	if err != nil {
		return res, err
	}
	res.BaselineNs = baseNs
	res.CandidateNs = candNs
	res.OutputsMatch = bytes.Equal(baseOut, candOut)
	if !res.OutputsMatch {
		res.RejectReason = "ERR_AB_OUTPUT_MISMATCH"
		return res, nil
	}
	if candidateShards == baselineShards {
		res.RejectReason = "NO_PARAMETER_CHANGE"
		return res, nil
	}
	if candNs < baseNs {
		res.Promoted = true
	} else {
		res.RejectReason = "CANDIDATE_NOT_FASTER"
	}
	return res, nil
}

func measureIsolatedStoreWorkload(dir string, numShards int, key *[32]byte) ([]byte, int64, error) {
	st, err := OpenUnifiedUltimateStore(dir, numShards, key)
	if err != nil {
		return nil, 0, err
	}
	defer st.Close()

	const keys = 64
	for i := 0; i < keys; i++ {
		k := fmt.Sprintf("ab/k-%03d", i)
		v := []byte(fmt.Sprintf("payload-for-%03d-xyz-sovereign-memory", i))
		if _, err := st.PutPublic(k, v); err != nil {
			return nil, 0, err
		}
	}

	var digest bytes.Buffer
	start := time.Now()
	for round := 0; round < 8; round++ {
		for i := 0; i < keys; i++ {
			k := fmt.Sprintf("ab/k-%03d", i)
			v, _, ok := st.GetPublic(k)
			if !ok {
				return nil, 0, fmt.Errorf("missing key %s", k)
			}
			if round == 0 {
				digest.Write(v)
			}
		}
	}
	return digest.Bytes(), time.Since(start).Nanoseconds(), nil
}
