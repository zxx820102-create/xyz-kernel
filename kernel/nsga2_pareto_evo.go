package kernel

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

// EvoGenome represents a high-dimensional 10-knob kernel genome that would explode a fixed grid
// (10^10+ combinations), searched in milliseconds by NSGA-II evolutionary multi-objective optimization.
type EvoGenome struct {
	GroupCommitBatch   int  // 1..512
	BloomKB            int  // 4..256
	CacheLinePad       int  // 8, 64, 128
	SnapshotEveryNWAL  int  // 500..50000
	LSMCompactionRatio int  // 2..16
	MmapPrefetchPages  int  // 1..64
	WALBufferKB        int  // 4..512
	UseMmapColdStart   bool // true/false
	SyncOnCommit       bool // hard safety gate: must be true
	SecurityBits       int  // hard safety gate: must be >= 256
}

type nsgaIndividual struct {
	genome   EvoGenome
	vec      Vector12D
	rank     int
	crowding float64
}

func evalGenome(g EvoGenome, cal OnlineCalibration, nDocs int) Vector12D {
	// Map the 10-knob genome into our 12D online physics evaluator, incorporating LSM & prefetch effects.
	base := Evaluate12DOnline(Full12DKnob{
		Name:              fmt.Sprintf("B%d_M%dK_P%d_S%d_L%d_PF%d_MM%v", g.GroupCommitBatch, g.BloomKB, g.CacheLinePad, g.SnapshotEveryNWAL, g.LSMCompactionRatio, g.MmapPrefetchPages, g.UseMmapColdStart),
		GroupCommitBatch:  g.GroupCommitBatch,
		BloomBytes:        g.BloomKB * 1024,
		CacheLinePadBytes: g.CacheLinePad,
		SnapshotEveryNWAL: g.SnapshotEveryNWAL,
		SyncOnCommit:      g.SyncOnCommit,
		SecurityBits:      g.SecurityBits,
		UseMmapColdStart:  g.UseMmapColdStart,
	}, cal, nDocs)

	// LSM compaction ratio trades write-amp (lower at higher ratio) against read latency (more segments to check)
	lsmReadFactor := 1.0 + 0.015*float64(g.LSMCompactionRatio-2)
	lsmWriteBenefit := 1.0 / (1.0 + 0.08*math.Log2(float64(maxInt(2, g.LSMCompactionRatio))))
	prefetchSpeedup := 1.0 / (1.0 + 0.04*math.Log2(float64(maxInt(1, g.MmapPrefetchPages))))

	base.Values[0] = round4(base.Values[0] * lsmReadFactor * prefetchSpeedup)
	base.Values[2] = round4(base.Values[2] + float64(g.WALBufferKB)*0.25 + float64(g.MmapPrefetchPages)*4.0)
	base.Values[4] = round4(math.Max(1.0, base.Values[4]*lsmWriteBenefit))
	return base
}

func randomSafeGenome(rng *rand.Rand) EvoGenome {
	pads := []int{8, 64, 128}
	return EvoGenome{
		GroupCommitBatch:   1 + rng.Intn(256),
		BloomKB:            4 + rng.Intn(124),
		CacheLinePad:       pads[rng.Intn(len(pads))],
		SnapshotEveryNWAL:  500 + rng.Intn(29500),
		LSMCompactionRatio: 2 + rng.Intn(15),
		MmapPrefetchPages:  1 + rng.Intn(64),
		WALBufferKB:        4 + rng.Intn(252),
		UseMmapColdStart:   rng.Intn(2) == 1,
		SyncOnCommit:       true,
		SecurityBits:       256,
	}
}

func crossoverAndMutate(rng *rand.Rand, a, b EvoGenome) EvoGenome {
	c := a
	if rng.Intn(2) == 1 {
		c.GroupCommitBatch = b.GroupCommitBatch
	}
	if rng.Intn(2) == 1 {
		c.BloomKB = b.BloomKB
	}
	if rng.Intn(2) == 1 {
		c.CacheLinePad = b.CacheLinePad
	}
	if rng.Intn(2) == 1 {
		c.SnapshotEveryNWAL = b.SnapshotEveryNWAL
	}
	if rng.Intn(2) == 1 {
		c.LSMCompactionRatio = b.LSMCompactionRatio
	}
	if rng.Intn(2) == 1 {
		c.MmapPrefetchPages = b.MmapPrefetchPages
	}
	if rng.Intn(2) == 1 {
		c.WALBufferKB = b.WALBufferKB
	}
	if rng.Intn(2) == 1 {
		c.UseMmapColdStart = b.UseMmapColdStart
	}

	// Targeted mutations (25% chance per gene)
	if rng.Float64() < 0.25 {
		c.GroupCommitBatch = clampInt(c.GroupCommitBatch+rng.Intn(65)-32, 1, 512)
	}
	if rng.Float64() < 0.25 {
		c.BloomKB = clampInt(c.BloomKB+rng.Intn(33)-16, 4, 256)
	}
	if rng.Float64() < 0.25 {
		pads := []int{8, 64, 128}
		c.CacheLinePad = pads[rng.Intn(len(pads))]
	}
	if rng.Float64() < 0.25 {
		c.SnapshotEveryNWAL = clampInt(c.SnapshotEveryNWAL+rng.Intn(4001)-2000, 500, 50000)
	}
	if rng.Float64() < 0.25 {
		c.LSMCompactionRatio = clampInt(c.LSMCompactionRatio+rng.Intn(5)-2, 2, 16)
	}
	if rng.Float64() < 0.25 {
		c.MmapPrefetchPages = clampInt(c.MmapPrefetchPages+rng.Intn(17)-8, 1, 64)
	}
	if rng.Float64() < 0.25 {
		c.WALBufferKB = clampInt(c.WALBufferKB+rng.Intn(65)-32, 4, 512)
	}
	if rng.Float64() < 0.20 {
		c.UseMmapColdStart = !c.UseMmapColdStart
	}
	// Hard safety invariant preserved across all mutations
	c.SyncOnCommit = true
	c.SecurityBits = 256
	return c
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// fastNonDominatedSort partitions population into Pareto fronts F0, F1, F2, ...
func fastNonDominatedSort(pop []*nsgaIndividual) [][]*nsgaIndividual {
	n := len(pop)
	domList := make([][]int, n)
	domCount := make([]int, n)
	var fronts [][]*nsgaIndividual
	var f0 []int

	for p := 0; p < n; p++ {
		for q := 0; q < n; q++ {
			if p == q {
				continue
			}
			if strictlyDominates12D(pop[p].vec, pop[q].vec) {
				domList[p] = append(domList[p], q)
			} else if strictlyDominates12D(pop[q].vec, pop[p].vec) {
				domCount[p]++
			}
		}
		if domCount[p] == 0 {
			pop[p].rank = 0
			f0 = append(f0, p)
		}
	}

	cur := f0
	rank := 0
	for len(cur) > 0 {
		var front []*nsgaIndividual
		var next []int
		for _, p := range cur {
			front = append(front, pop[p])
			for _, q := range domList[p] {
				domCount[q]--
				if domCount[q] == 0 {
					pop[q].rank = rank + 1
					next = append(next, q)
				}
			}
		}
		fronts = append(fronts, front)
		rank++
		cur = next
	}
	return fronts
}

// assignCrowdingDistance preserves diversity along the 12D Pareto frontier.
func assignCrowdingDistance(front []*nsgaIndividual) {
	l := len(front)
	if l == 0 {
		return
	}
	for _, ind := range front {
		ind.crowding = 0
	}
	if l <= 2 {
		for _, ind := range front {
			ind.crowding = math.Inf(1)
		}
		return
	}
	for m := 0; m < 12; m++ {
		sort.Slice(front, func(i, j int) bool { return front[i].vec.Values[m] < front[j].vec.Values[m] })
		front[0].crowding = math.Inf(1)
		front[l-1].crowding = math.Inf(1)
		span := front[l-1].vec.Values[m] - front[0].vec.Values[m]
		if span < 1e-12 {
			continue
		}
		for i := 1; i < l-1; i++ {
			if !math.IsInf(front[i].crowding, 1) {
				front[i].crowding += (front[i+1].vec.Values[m] - front[i-1].vec.Values[m]) / span
			}
		}
	}
}

// NSGA2Report summarizes evolutionary convergence across generations on the 10-knob, 12D space.
type NSGA2Report struct {
	Generations       int       `json:"generations"`
	PopulationSize    int       `json:"population_size"`
	Gen0BestLatencyUS float64   `json:"gen0_best_latency_us"`
	FinalBestLatUS    float64   `json:"final_best_latency_us"`
	Front0Size        int       `json:"front0_size"`
	EvolvedKnee       Vector12D `json:"evolved_knee"`
	EvolvedGenome     EvoGenome `json:"evolved_genome"`
}

// RunNSGA2Evolution runs deterministic-seed NSGA-II over the 10-knob, 12-objective space.
func RunNSGA2Evolution(cal OnlineCalibration, nDocs, popSize, generations int, seed int64) NSGA2Report {
	rng := rand.New(rand.NewSource(seed))
	pop := make([]*nsgaIndividual, popSize)
	gen0BestLat := math.Inf(1)
	for i := 0; i < popSize; i++ {
		g := randomSafeGenome(rng)
		v := evalGenome(g, cal, nDocs)
		if v.Values[0] < gen0BestLat {
			gen0BestLat = v.Values[0]
		}
		pop[i] = &nsgaIndividual{genome: g, vec: v}
	}

	for gen := 0; gen < generations; gen++ {
		// Create offspring via binary tournament + crossover + mutation
		offspring := make([]*nsgaIndividual, popSize)
		for i := 0; i < popSize; i++ {
			p1 := tournamentSelect(rng, pop)
			p2 := tournamentSelect(rng, pop)
			childG := crossoverAndMutate(rng, p1.genome, p2.genome)
			offspring[i] = &nsgaIndividual{genome: childG, vec: evalGenome(childG, cal, nDocs)}
		}
		combined := append(pop, offspring...)
		fronts := fastNonDominatedSort(combined)

		nextPop := make([]*nsgaIndividual, 0, popSize)
		for _, f := range fronts {
			assignCrowdingDistance(f)
			if len(nextPop)+len(f) <= popSize {
				nextPop = append(nextPop, f...)
			} else {
				sort.Slice(f, func(i, j int) bool { return f[i].crowding > f[j].crowding })
				need := popSize - len(nextPop)
				nextPop = append(nextPop, f[:need]...)
				break
			}
		}
		pop = nextPop
	}

	fronts := fastNonDominatedSort(pop)
	f0 := fronts[0]
	bestLat := math.Inf(1)
	for _, ind := range f0 {
		if ind.vec.Values[0] < bestLat {
			bestLat = ind.vec.Values[0]
		}
	}

	// Pick Utopia knee on Front 0
	var minV, maxV [12]float64
	for d := 0; d < 12; d++ {
		minV[d] = math.Inf(1)
		maxV[d] = math.Inf(-1)
		for _, ind := range f0 {
			lv := math.Log1p(ind.vec.Values[d])
			if lv < minV[d] {
				minV[d] = lv
			}
			if lv > maxV[d] {
				maxV[d] = lv
			}
		}
	}
	kneeIdx := 0
	bestDist := math.Inf(1)
	for i, ind := range f0 {
		sumSq := 0.0
		for d := 0; d < 12; d++ {
			span := maxV[d] - minV[d]
			norm := 0.0
			if span > 1e-12 {
				norm = (math.Log1p(ind.vec.Values[d]) - minV[d]) / span
			}
			sumSq += norm * norm
		}
		dist := math.Sqrt(sumSq)
		if dist < bestDist {
			bestDist = dist
			kneeIdx = i
		}
	}

	return NSGA2Report{
		Generations:       generations,
		PopulationSize:    popSize,
		Gen0BestLatencyUS: round4(gen0BestLat),
		FinalBestLatUS:    round4(bestLat),
		Front0Size:        len(f0),
		EvolvedKnee:       f0[kneeIdx].vec,
		EvolvedGenome:     f0[kneeIdx].genome,
	}
}

func tournamentSelect(rng *rand.Rand, pop []*nsgaIndividual) *nsgaIndividual {
	a := pop[rng.Intn(len(pop))]
	b := pop[rng.Intn(len(pop))]
	if a.rank < b.rank {
		return a
	}
	if b.rank < a.rank {
		return b
	}
	if a.crowding > b.crowding {
		return a
	}
	return b
}
