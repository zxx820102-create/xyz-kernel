package kernel

// MutantCase represents a deliberately injected lethal bug used to TEST THE TEST SUITE ITSELF.
// If a test suite still reports PASS when a lethal mutant is active, the test suite is proven
// weak/rubber-stamping and MUST NOT be trusted to approve a release!
type MutantCase struct {
	Name   string
	Mutate func() bool // returns true if the candidate test suite WRONGLY passed the mutant!
}

// MutationAuditReport quantifies whether our test suite actually catches real bugs.
type MutationAuditReport struct {
	TotalMutants    int
	KilledMutants   int
	SurvivedMutants []string
	KillRate        float64
	SuiteTrustable  bool
}

// AuditTestSuiteWithMutants executes a suite of lethal mutants against a verifier function.
// A test suite is Trustable ONLY if KillRate == 1.0 (100% of lethal mutants killed!).
func AuditTestSuiteWithMutants(mutants []MutantCase) MutationAuditReport {
	rep := MutationAuditReport{TotalMutants: len(mutants)}
	for _, m := range mutants {
		survived := m.Mutate()
		if survived {
			rep.SurvivedMutants = append(rep.SurvivedMutants, m.Name)
		} else {
			rep.KilledMutants++
		}
	}
	if rep.TotalMutants > 0 {
		rep.KillRate = float64(rep.KilledMutants) / float64(rep.TotalMutants)
	}
	rep.SuiteTrustable = rep.TotalMutants > 0 && len(rep.SurvivedMutants) == 0
	return rep
}
