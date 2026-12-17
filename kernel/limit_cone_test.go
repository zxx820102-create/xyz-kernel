package kernel

import "testing"

func TestNestedLimitConeArbitraryNDimTensor(t *testing.T) {
	tensor := DefaultNestedLimitConeTensor()
	// Dynamically extend beyond 8 dimensions (here 12 -> 13 axes with zero schema change!)
	tensor.AddAxis(ConeAxis{
		ID: "bio.dna_proofread", Level: ConeBio, Name: "三阶DNA校对错误率",
		Unit: "err/bp", Current: 1e-9, PhysicalFloor: 1e-10, LowerIsBetter: true,
	})
	if len(tensor.Axes) != 15 {
		t.Fatalf("expected 15 dynamic axes, got %d", len(tensor.Axes))
	}

	// 1. All impossibility walls (CAP/FLP, Gödel non-self-verify, No-Cloning) must be respected fail-closed
	if v := tensor.AuditImpossibilityWalls(); len(v) != 0 {
		t.Fatalf("impossibility walls violated: %v", v)
	}
	// Inject a dishonest wall breach -> MUST be caught
	tensor.AddAxis(ConeAxis{ID: "wall.fake", Level: ConeCosmic, Name: "假装自证", Impossibility: true, FailClosedOK: false})
	if v := tensor.AuditImpossibilityWalls(); len(v) != 1 {
		t.Fatalf("expected 1 wall violation caught, got %v", v)
	}

	// 2. Verify largest-gap cone automatically surfaces to #1 (Landauer physics floor -> spawn tax -> group fsync)
	ranked := tensor.RankByLargestGap()
	if len(ranked) < 9 {
		t.Fatalf("expected >=9 approachable cones, got %d", len(ranked))
	}
	if ranked[0].ID != "phys.landauer_erase" {
		t.Fatalf("expected largest physical gap to be Landauer energy, got %+v", ranked[0])
	}
	// Verify our 128B cache-line optimization is already within ~0.64 orders of magnitude of physical floor!
	foundCache := false
	for _, ax := range ranked {
		if ax.ID == "xyz.cache_line" {
			foundCache = true
			if ax.Log10Gap > 1.0 {
				t.Fatalf("cache-line cone should be within 1 order of magnitude of floor, got log10=%.3f", ax.Log10Gap)
			}
		}
	}
	if !foundCache {
		t.Fatal("xyz.cache_line axis missing")
	}
	t.Logf("TOP 3 LARGEST-GAP CONES: #1 %s (log10=%.2f) | #2 %s (log10=%.2f) | #3 %s (log10=%.2f)",
		ranked[0].ID, ranked[0].Log10Gap, ranked[1].ID, ranked[1].Log10Gap, ranked[2].ID, ranked[2].Log10Gap)
}
