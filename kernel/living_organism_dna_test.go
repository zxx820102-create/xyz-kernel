package kernel

import (
	"math/rand"
	"testing"
)

func TestLivingOrganismDNADoubleHelixRecombinationAndLiveJEPA(t *testing.T) {
	// 1. Probe REAL hardware on this Mac (zero synthetic mocks for host calibration!)
	cal, err := ProbeHostHardwareLive(t.TempDir())
	if err != nil {
		t.Fatalf("ProbeHostHardwareLive failed: %v", err)
	}
	jepa := NewJEPAWorldModel()
	rng := rand.New(rand.NewSource(20261215))

	// 2. Ancestor Generation 0: Parent X (high-throughput server DNA) × Parent Y (low-RAM mobile DNA)
	parentX := OrganismGenome{
		Generation: 0,
		LineageTag: "Ancestor-X-Throughput",
		Knob: Full12DKnob{
			Name: "AncX", GroupCommitBatch: 256, BloomBytes: 262144,
			CacheLinePadBytes: 128, SnapshotEveryNWAL: 500,
			SyncOnCommit: true, SecurityBits: 256, UseMmapColdStart: false,
		},
		HebbianDecay: 0.90, JEPALearningLR: 0.05, JEPAEMADecay: 0.95, PIDGainKp: 0.8, FECRedundancy: 0.20,
	}
	parentX.SealGenomeHash()

	parentY := OrganismGenome{
		Generation: 0,
		LineageTag: "Ancestor-Y-CompactMmap",
		Knob: Full12DKnob{
			Name: "AncY", GroupCommitBatch: 32, BloomBytes: 32768,
			CacheLinePadBytes: 64, SnapshotEveryNWAL: 200,
			SyncOnCommit: true, SecurityBits: 256, UseMmapColdStart: true,
		},
		HebbianDecay: 0.78, JEPALearningLR: 0.08, JEPAEMADecay: 0.96, PIDGainKp: 1.1, FECRedundancy: 0.35,
	}
	parentY.SealGenomeHash()

	// Unsafe mutant (SyncOnCommit=false) MUST be rejected by falsifier gate!
	unsafeMutant := parentX
	unsafeMutant.LineageTag = "Unsafe-NoFsync"
	unsafeMutant.Knob.SyncOnCommit = false
	unsafeMutant.SealGenomeHash()
	unsafePheno := ExpressAndEvaluate(unsafeMutant, EnvBalancedMac, cal, 10000, jepa)
	if unsafePheno.PassedFalsifiers || unsafePheno.FitnessScore != 0 || unsafePheno.JEPAPlanAction != ActionAuditImmune {
		t.Fatalf("unsafe mutant must fail falsifiers and trigger JEPA immune reflex! got=%+v", unsafePheno)
	}

	// 3. Evolve 3 generations (Grandparents -> Parents -> Children -> Grandchildren) via XY×XX crossover
	lineage := []OrganismGenome{parentX, parentY}
	pool := []OrganismGenome{parentX, parentY}

	bestGen0 := ExpressAndEvaluate(parentX, EnvBalancedMac, cal, 10000, jepa).FitnessScore
	if fY := ExpressAndEvaluate(parentY, EnvBalancedMac, cal, 10000, jepa).FitnessScore; fY > bestGen0 {
		bestGen0 = fY
	}
	bestFinal := bestGen0
	var champion OrganismGenome

	for gen := 1; gen <= 3; gen++ {
		var nextGen []OrganismGenome
		for c := 0; c < 6; c++ {
			px := pool[rng.Intn(len(pool))]
			py := pool[rng.Intn(len(pool))]
			child := RecombineGenomes(px, py, rng, "HelixChild")
			pheno := ExpressAndEvaluate(child, EnvBalancedMac, cal, 10000, jepa)
			if pheno.PassedFalsifiers {
				lineage = append(lineage, child)
				nextGen = append(nextGen, child)
				if pheno.FitnessScore >= bestFinal {
					bestFinal = pheno.FitnessScore
					champion = child
				}
			}
		}
		if len(nextGen) < 2 {
			t.Fatalf("gen %d produced too few viable children", gen)
		}
		pool = nextGen
	}

	// 4. Verify complete multi-generation cryptographic ancestry DAG (0 tampering, 0 cycles)
	if err := VerifyAncestryDAG(lineage); err != nil {
		t.Fatalf("VerifyAncestryDAG failed: %v", err)
	}
	// Tamper check on ancestry DAG
	tampered := append([]OrganismGenome(nil), lineage...)
	tampered[len(tampered)-1].HebbianDecay = 0.123
	if err := VerifyAncestryDAG(tampered); err == nil {
		t.Fatalf("expected ERR_GENOME_HASH_TAMPERED on modified child")
	}

	// 5. Epigenetic Expression Test: SAME champion DNA expresses different phenotypes on Mobile vs Datacenter vs HostileNet!
	if champion.GenomeHash == "" {
		champion = pool[0]
	}
	pMobile := ExpressAndEvaluate(champion, EnvMobileBattery, cal, 10000, jepa)
	pDC := ExpressAndEvaluate(champion, EnvDatacenter, cal, 10000, jepa)
	pHostile := ExpressAndEvaluate(champion, EnvHostileNet, cal, 10000, jepa)
	if pMobile.EffectiveKnob.BloomBytes > 65536 || pDC.EffectiveKnob.GroupCommitBatch < 128 || pHostile.EffectiveFEC < 0.35 {
		t.Fatalf("epigenetic switching failed: mobileBloom=%d dcBatch=%d hostileFEC=%.2f",
			pMobile.EffectiveKnob.BloomBytes, pDC.EffectiveKnob.GroupCommitBatch, pHostile.EffectiveFEC)
	}

	t.Logf("DNA DOUBLE-HELIX + LIVE JEPA ORGANISM: Host(CAS=%.1fns mmap=%.1fns fsync=%.0fus) | Gen0->Gen3 fitness=%.2f->%.2f | Lineage=%d verified genomes | Epigenetics(MobileBloom=%dB DCBatch=%d HostileFEC=%.0f%%)",
		cal.ProbedCASNS, cal.ProbedMmapNS, cal.ProbedFsyncUS, bestGen0, bestFinal, len(lineage),
		pMobile.EffectiveKnob.BloomBytes, pDC.EffectiveKnob.GroupCommitBatch, pHostile.EffectiveFEC*100)
}
