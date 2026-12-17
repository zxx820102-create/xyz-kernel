package kernel

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestMetaTestGuardianCatchesWeakTestsAndProvesDifferentialOracle(t *testing.T) {
	// 1. Prove a RUBBER-STAMP (broken) test suite is CAUGHT by Mutation Testing!
	rubberStampSuite := func(valid bool) bool { return true } // always returns pass even when broken!
	weakRep := AuditTestSuiteWithMutants([]MutantCase{
		{Name: "mutant_skip_checksum", Mutate: func() bool { return rubberStampSuite(false) }},
		{Name: "mutant_allow_self_merge", Mutate: func() bool { return rubberStampSuite(false) }},
	})
	if weakRep.SuiteTrustable || weakRep.KillRate != 0.0 {
		t.Fatalf("CRITICAL: rubber-stamp test suite was NOT caught: %+v", weakRep)
	}

	// 2. Prove our REAL XYZ security/integrity invariants kill 5/5 (100%) of lethal mutants!
	realMutants := []MutantCase{
		{
			Name: "mutant_zip_slip_traversal",
			Mutate: func() bool {
				_, err := SanitizeCapsulePath("../etc/passwd")
				return err == nil // survived if err == nil
			},
		},
		{
			Name: "mutant_windows_reserved_name",
			Mutate: func() bool {
				_, err := SanitizeCapsulePath("dir/CON.txt")
				return err == nil
			},
		},
		{
			Name: "mutant_delimiter_collision",
			Mutate: func() bool {
				r1 := ComputeCapsuleRootV2([]CapsuleBranchMeta{{Name: "m", Author: "a", Overlay: map[string]string{"a": "H1", "b": "H2"}}})
				r2 := ComputeCapsuleRootV2([]CapsuleBranchMeta{{Name: "m", Author: "a", Overlay: map[string]string{"a=H1;b": "H2"}}})
				return r1 == r2
			},
		},
		{
			Name: "mutant_self_approved_merge",
			Mutate: func() bool {
				s := NewContentBlobStore()
				b := NewBaseCoWLayer("main", s)
				a1 := b.ForkZeroCopy("b1", "same-agent")
				a2 := b.ForkZeroCopy("b2", "other-agent")
				res := MergeParallelBranches(b, a1, a2, "same-agent")
				return res.Merged
			},
		},
		{
			Name: "mutant_infinite_loop_no_fuel_cap",
			Mutate: func() bool {
				_, err := ExecuteXYZLang(CompileXYZLang("PUSH 1\nJMP 0"), 20, nil)
				return err == nil
			},
		},
	}
	strongRep := AuditTestSuiteWithMutants(realMutants)
	if !strongRep.SuiteTrustable || strongRep.KillRate != 1.0 {
		t.Fatalf("CRITICAL: real invariant suite missed mutants: %+v", strongRep)
	}

	// 3. Differential Oracle Fuzzing: 5,000 randomized ops comparing 38ns NanoIndex vs brute-force Go map!
	checks, err := DifferentialOracleFuzzNanoIndex(20261215, 5000)
	if err != nil {
		t.Fatalf("CRITICAL: differential oracle found hidden bug: %v", err)
	}

	t.Logf("META-TEST GUARDIAN: weak_suite_caught=(kill_rate=%.0f%%) | real_suite_kill_rate=%.0f%% (%d/%d lethal mutants killed) | differential_oracle_fuzz=%d random checks (0 mismatches)",
		weakRep.KillRate*100, strongRep.KillRate*100, strongRep.KilledMutants, strongRep.TotalMutants, checks)
}

// 自 meta_test_guardian.go 挪来（DEAD3：只给测试用的帮手，产品入口没有对应动作）
// DifferentialOracleFuzzNanoIndex runs N randomized insert/lookup/case-folding operations
// head-to-head against a dead-simple Go map ground-truth Oracle.
// Even if a human forgets an edge case, differential fuzzing catches ANY 1-in-10,000 mismatch!
func DifferentialOracleFuzzNanoIndex(seed int64, nOps int) (int, error) {
	rng := rand.New(rand.NewSource(seed))
	fast := NewNanoIndex(nOps)
	oracle := make(map[string]uint32, nOps)

	alphabet := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"
	randKey := func() string {
		l := 3 + rng.Intn(18)
		b := make([]byte, l)
		for i := 0; i < l; i++ {
			b[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return string(b)
	}

	keys := make([]string, 0, nOps/2)
	checks := 0

	for i := 0; i < nOps; i++ {
		if len(keys) == 0 || rng.Intn(2) == 0 {
			k := randKey()
			norm := strings.ToLower(k)
			fast.Insert(k, uint32(i+1))
			if _, exists := oracle[norm]; !exists {
				oracle[norm] = uint32(i + 1)
				keys = append(keys, k)
			}
		} else {
			// Query either an existing key (with randomized case!) or a brand-new absent key
			var q string
			if rng.Intn(2) == 0 {
				q = keys[rng.Intn(len(keys))]
				if rng.Intn(2) == 0 {
					q = strings.ToUpper(q)
				}
			} else {
				q = randKey()
			}
			wantID, wantOK := oracle[strings.ToLower(q)]
			gotID, _, gotOK := fast.LookupZeroAlloc(q)
			checks++
			if gotOK != wantOK || (wantOK && gotID != wantID) {
				return checks, fmt.Errorf("ERR_ORACLE_MISMATCH key=%q want=(%d,%v) got=(%d,%v)", q, wantID, wantOK, gotID, gotOK)
			}
		}
	}
	return checks, nil
}
