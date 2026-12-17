package kernel

import "testing"

func TestLiveNestedLimitConeTensorMeasuresRealValues(t *testing.T) {
	tensor := LiveNestedLimitConeTensor()
	if walls := tensor.AuditImpossibilityWalls(); len(walls) != 0 {
		t.Fatalf("impossibility walls violated: %v", walls)
	}
	seen := map[string]float64{}
	for _, ax := range tensor.Axes {
		seen[ax.ID] = ax.Current
	}
	for _, id := range []string{"xyz.atomic_lease", "xyz.merkle_sha256", "xyz.aes256_gcm", "xyz.l1_bloom_index"} {
		if seen[id] <= 0 {
			t.Fatalf("expected positive live reading for %s, got %v", id, seen[id])
		}
	}
	if ranked := tensor.RankByLargestGap(); len(ranked) == 0 {
		t.Fatalf("expected non-empty ranked gaps")
	}
}
