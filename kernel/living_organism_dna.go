package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
)

// EpigeneticEnv represents the runtime environment that modulates HOW the same DNA sequence
// is expressed (biological epigenetics / methylation: same genes, adaptive phenotype!).
type EpigeneticEnv string

const (
	EnvBalancedMac   EpigeneticEnv = "balanced_mac"
	EnvMobileBattery EpigeneticEnv = "mobile_battery"
	EnvDatacenter    EpigeneticEnv = "datacenter_throughput"
	EnvHostileNet    EpigeneticEnv = "hostile_network"
)

// OrganismGenome is a living XYZ kernel DNA strand containing real operational alleles
// (storage batching, Bloom sizing, mmap cold-start, Hebbian sleep decay, JEPA learning rate,
// PID damping, and security floor) plus full cryptographic multi-generation ancestry.
type OrganismGenome struct {
	GenomeHash  string `json:"genome_hash"`
	Generation  int    `json:"generation"`
	ParentXHash string `json:"parent_x_hash,omitempty"`
	ParentYHash string `json:"parent_y_hash,omitempty"`
	LineageTag  string `json:"lineage_tag"`

	// Structural alleles (directly map to real Full12DKnob + JEPA + Hebbian + PID parameters)
	Knob           Full12DKnob `json:"knob"`
	HebbianDecay   float64     `json:"hebbian_decay"`  // REM sleep synaptic pruning decay in [0.5, 0.98]
	JEPALearningLR float64     `json:"jepa_lr"`        // JEPA online learning rate in [0.01, 0.15]
	JEPAEMADecay   float64     `json:"jepa_ema_decay"` // Target encoder EMA tau in [0.85, 0.995]
	PIDGainKp      float64     `json:"pid_kp"`         // Homeostasis proportional damping gain
	FECRedundancy  float64     `json:"fec_redundancy"` // RS parity ratio in [0.15, 0.50]
}

// ExpressedPhenotype is the active runtime configuration produced after Epigenetic regulation
// modulates an OrganismGenome for a specific physical environment (without altering its DNA!).
type ExpressedPhenotype struct {
	Env              EpigeneticEnv `json:"env"`
	EffectiveKnob    Full12DKnob   `json:"effective_knob"`
	EffectiveFEC     float64       `json:"effective_fec"`
	EffectiveDecay   float64       `json:"effective_decay"`
	Evaluated12D     Vector12D     `json:"evaluated_12d"`
	LiveOrganState   OrganSnapshot `json:"live_organ_state"`
	JEPAPlanAction   OrganAction   `json:"jepa_plan_action"`
	JEPAPlanEnergy   float64       `json:"jepa_plan_energy"`
	FitnessScore     float64       `json:"fitness_score"`
	PassedFalsifiers bool          `json:"passed_falsifiers"`
}

// SealGenomeHash computes the deterministic SHA-256 identity of a genome (excluding its own hash field).
func (g *OrganismGenome) SealGenomeHash() string {
	cp := *g
	cp.GenomeHash = ""
	raw, _ := json.Marshal(cp)
	sum := sha256.Sum256(raw)
	g.GenomeHash = hex.EncodeToString(sum[:16])
	return g.GenomeHash
}

// RecombineGenomes performs true two-parent DNA sexual recombination (XY × XX crossover +
// controlled mutation + strict ancestral lineage linking). Neither parent is mutated.
func RecombineGenomes(parentX, parentY OrganismGenome, rng *rand.Rand, lineageTag string) OrganismGenome {
	pickBool := func(a, b bool) bool {
		if rng.Intn(2) == 0 {
			return a
		}
		return b
	}
	pickInt := func(a, b int) int {
		if rng.Intn(2) == 0 {
			return a
		}
		return b
	}
	blendFloat := func(a, b, lo, hi, mutSigma float64) float64 {
		alpha := rng.Float64()
		v := a*alpha + b*(1.0-alpha)
		if rng.Float64() < 0.35 {
			v += rng.NormFloat64() * mutSigma
		}
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		return v
	}

	gen := parentX.Generation
	if parentY.Generation > gen {
		gen = parentY.Generation
	}
	gen++

	batch := pickInt(parentX.Knob.GroupCommitBatch, parentY.Knob.GroupCommitBatch)
	if rng.Float64() < 0.35 {
		delta := rng.Intn(65) - 32
		batch += delta
		if batch < 8 {
			batch = 8
		}
		if batch > 512 {
			batch = 512
		}
	}
	bloom := pickInt(parentX.Knob.BloomBytes, parentY.Knob.BloomBytes)
	if rng.Float64() < 0.35 {
		bloom = int(float64(bloom) * (0.85 + rng.Float64()*0.30))
		if bloom < 16384 {
			bloom = 16384
		}
		if bloom > 1<<20 {
			bloom = 1 << 20
		}
	}
	snapN := pickInt(parentX.Knob.SnapshotEveryNWAL, parentY.Knob.SnapshotEveryNWAL)
	if snapN < 100 {
		snapN = 100
	}
	pad := pickInt(parentX.Knob.CacheLinePadBytes, parentY.Knob.CacheLinePadBytes)
	if pad < 64 {
		pad = 64
	}

	child := OrganismGenome{
		Generation:  gen,
		ParentXHash: parentX.GenomeHash,
		ParentYHash: parentY.GenomeHash,
		LineageTag:  lineageTag,
		Knob: Full12DKnob{
			Name:              fmt.Sprintf("G%d_%s", gen, lineageTag),
			GroupCommitBatch:  batch,
			BloomBytes:        bloom,
			CacheLinePadBytes: pad,
			SnapshotEveryNWAL: snapN,
			SyncOnCommit:      parentX.Knob.SyncOnCommit && parentY.Knob.SyncOnCommit, // safety-conservative inheritance
			SecurityBits:      maxInt(parentX.Knob.SecurityBits, parentY.Knob.SecurityBits),
			UseMmapColdStart:  pickBool(parentX.Knob.UseMmapColdStart, parentY.Knob.UseMmapColdStart),
		},
		HebbianDecay:   blendFloat(parentX.HebbianDecay, parentY.HebbianDecay, 0.50, 0.98, 0.04),
		JEPALearningLR: blendFloat(parentX.JEPALearningLR, parentY.JEPALearningLR, 0.01, 0.15, 0.01),
		JEPAEMADecay:   blendFloat(parentX.JEPAEMADecay, parentY.JEPAEMADecay, 0.85, 0.995, 0.01),
		PIDGainKp:      blendFloat(parentX.PIDGainKp, parentY.PIDGainKp, 0.10, 2.00, 0.10),
		FECRedundancy:  blendFloat(parentX.FECRedundancy, parentY.FECRedundancy, 0.15, 0.50, 0.03),
	}
	child.SealGenomeHash()
	return child
}

// Vector12DToOrganSnapshot bridges REAL host-calibrated 12D engineering telemetry directly into
// the 8 vital organ channels of JEPAWorldModel (eliminating the Sim-to-Real seam!).
func Vector12DToOrganSnapshot(v Vector12D, cal OnlineCalibration) OrganSnapshot {
	clamp01 := func(x float64) float64 {
		if x < 0.05 {
			return 0.05
		}
		if x > 0.98 {
			return 0.98
		}
		return x
	}
	var snap OrganSnapshot
	// [0] Heart (throughput / amortized latency health): lower latency_us => healthier
	snap[0] = clamp01(1.0 / (1.0 + v.Values[0]/80.0))
	// [1] Lungs (tail latency / IO breathing smoothness)
	snap[1] = clamp01(1.0 / (1.0 + (v.Values[1]-1.0)/3.0))
	// [2] Liver (disk/write-amplification cleanliness)
	snap[2] = clamp01(1.0 / (1.0 + v.Values[4]/4.0))
	// [3] Immune (security & zero-data-loss RPO=0 integrity)
	if v.SafetyPass {
		snap[3] = 0.96
	} else {
		snap[3] = 0.10 // triggers Cerebellum immune reflex!
	}
	// [4] Brain (cold-start & human-instant responsiveness)
	snap[4] = clamp01(1.0 / (1.0 + v.Values[6]/10.0))
	// [5] Spine (multicore contention headroom)
	snap[5] = clamp01(1.0 / (1.0 + math.Max(0, v.Values[10]-1.0)))
	// [6] Memory (Bloom precision & RAM discipline)
	snap[6] = clamp01(1.0 - v.Values[7]*5.0)
	// [7] Energy (silicon + SSD energy efficiency)
	snap[7] = clamp01(1.0 / (1.0 + v.Values[5]/500.0))
	// Store normalized live hardware constants in channels 8..11 for full observability
	snap[8] = cal.ProbedCounterNS / 10.0
	snap[9] = cal.ProbedCASNS / 50.0
	snap[10] = cal.ProbedMmapNS / 100.0
	snap[11] = cal.ProbedFsyncUS / 1000.0
	return snap
}

// ExpressAndEvaluate applies Epigenetic regulation for `env`, evaluates the genome on REAL
// host calibration (`cal`), feeds the live organ snapshot into `jepa` for Prefrontal MPC planning,
// and computes a falsifier-gated fitness score (higher is better; 0 if any safety invariant fails).
func ExpressAndEvaluate(g OrganismGenome, env EpigeneticEnv, cal OnlineCalibration, nDocs int, jepa *JEPAWorldModel) ExpressedPhenotype {
	effKnob := g.Knob
	effFEC := g.FECRedundancy
	effDecay := g.HebbianDecay

	// Epigenetic modulation (same DNA expresses differently per environment!)
	switch env {
	case EnvMobileBattery:
		if effKnob.BloomBytes > 65536 {
			effKnob.BloomBytes = 65536 // silence heavy RAM allocation on battery devices
		}
		effKnob.UseMmapColdStart = true
		effDecay = math.Min(0.95, effDecay+0.05)
	case EnvDatacenter:
		if effKnob.GroupCommitBatch < 128 {
			effKnob.GroupCommitBatch = 128 // boost group-commit amortization on datacenter NVMe
		}
		effKnob.CacheLinePadBytes = 128
	case EnvHostileNet:
		effFEC = math.Max(0.35, effFEC) // upregulate Reed-Solomon parity under packet loss
		if effKnob.SecurityBits < 256 {
			effKnob.SecurityBits = 256
		}
	}

	v12 := Evaluate12DOnline(effKnob, cal, nDocs)
	organSnap := Vector12DToOrganSnapshot(v12, cal)

	act := ActionHold
	planEnergy := 0.0
	if jepa != nil {
		act, planEnergy, _ = jepa.PrefrontalPlanMPC(organSnap)
	}

	passed := v12.SafetyPass && g.Knob.SecurityBits >= 256 && g.Knob.SyncOnCommit
	fitness := 0.0
	if passed {
		// Weighted homeostatic health across all 8 organs minus JEPA latent energy gap
		organMean := 0.0
		for i := 0; i < 8; i++ {
			organMean += organSnap[i]
		}
		organMean /= 8.0
		fitness = organMean*100.0 - planEnergy*2.0
		if fitness < 0.01 {
			fitness = 0.01
		}
	}

	return ExpressedPhenotype{
		Env:              env,
		EffectiveKnob:    effKnob,
		EffectiveFEC:     effFEC,
		EffectiveDecay:   effDecay,
		Evaluated12D:     v12,
		LiveOrganState:   organSnap,
		JEPAPlanAction:   act,
		JEPAPlanEnergy:   planEnergy,
		FitnessScore:     fitness,
		PassedFalsifiers: passed,
	}
}

// VerifyAncestryDAG verifies that every genome in `lineage` has a valid cryptographic hash
// and that every non-root child's ParentXHash and ParentYHash exist in an earlier generation.
func VerifyAncestryDAG(lineage []OrganismGenome) error {
	byHash := make(map[string]OrganismGenome, len(lineage))
	for _, g := range lineage {
		cp := g
		expected := cp.SealGenomeHash()
		if g.GenomeHash == "" || g.GenomeHash != expected {
			return fmt.Errorf("ERR_GENOME_HASH_TAMPERED:%s", g.LineageTag)
		}
		byHash[g.GenomeHash] = g
	}
	for _, g := range lineage {
		if g.Generation == 0 {
			continue
		}
		px, okX := byHash[g.ParentXHash]
		py, okY := byHash[g.ParentYHash]
		if !okX || !okY {
			return fmt.Errorf("ERR_MISSING_ANCESTOR:%s", g.LineageTag)
		}
		if px.Generation >= g.Generation || py.Generation >= g.Generation {
			return fmt.Errorf("ERR_ANCESTRY_CYCLE_OR_TIME_INVERSION:%s", g.LineageTag)
		}
	}
	return nil
}
