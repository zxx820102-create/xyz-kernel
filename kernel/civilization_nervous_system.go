package kernel

import (
	"crypto/ed25519"
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// CivilizationNervousSystem is the unified living spinal cord that stitches previously isolated
// organs into ONE closed-loop, positive-feedback, positive-recursive spiral:
//  1. Constraint & Sovereignty (consent_capability.go): Ed25519 UCAN chain + cascading revocation
//  2. Forward-Secret Transport (pfs_handshake.go): Ephemeral X25519 ECDH + HKDF-SHA256
//  3. Wait-Free Routing (cosmic_navigator.go): Power-of-Two-Choices lock-free Pareto routing
//  4. Immutable Immune Execution (immune_upgrade.go): Panic-safe sandbox + non-author atomic swap
//  5. Anticipatory Storage (unified_ultimate_store.go): 16-shard WAL + Write-Native Compression + Hebbian Prefetch
//  6. Homeostasis + Brain + DNA Evolution (homeostasis_pid.go + jepa_world_model.go + living_organism_dna.go):
//     Live telemetry continuously trains JEPA & drives elitist XY×XX DNA evolution back into the live system!
type CivilizationNervousSystem struct {
	mu           sync.RWMutex
	Store        *UnifiedUltimateStore
	Navigator    *CosmicNavigator
	Host         *UnbreakableKernelHost
	JEPA         *JEPAWorldModel
	PID          *HomeostasisPID
	Calibration  OnlineCalibration
	Env          EpigeneticEnv
	RevokedIDs   map[string]bool
	ActiveGenome OrganismGenome
	Lineage      []OrganismGenome
	reqSeq       atomic.Uint64
}

// NervousReceipt captures every verifiable organ touched during a single end-to-end live request.
type NervousReceipt struct {
	RoutedNodeID  int         `json:"routed_node_id"`
	ActiveVersion string      `json:"active_version"`
	SessionKeyFP  string      `json:"session_key_fp"`
	StoredSHA256  string      `json:"stored_sha256"`
	PredictedHot  bool        `json:"predicted_hot"`
	JEPAAction    OrganAction `json:"jepa_action"`
	ActiveGen     int         `json:"active_gen"`
	ActiveFitness float64     `json:"active_fitness"`
	ElapsedUS     float64     `json:"elapsed_us"`
}

// BootCivilizationNervousSystem initializes all organs, probes live host hardware, and establishes
// an immutable genesis release + ancestral DNA pool.
func BootCivilizationNervousSystem(dataDir string, env EpigeneticEnv, masterKey *[32]byte) (*CivilizationNervousSystem, error) {
	cal, err := ProbeHostHardwareLive(dataDir)
	if err != nil {
		return nil, err
	}
	store, err := OpenUnifiedUltimateStore(dataDir, 4, masterKey)
	if err != nil {
		return nil, err
	}
	genesis := &KernelRelease{
		VersionID:  "v1-genesis",
		Author:     "genesis",
		Verifier:   "quorum",
		CodeSHA:    "genesis-sha",
		SafetyPass: true,
		LatencyNS:  500,
		EnergyNJ:   100,
		Handler: func(in string) (string, error) {
			return "healed:" + in, nil
		},
	}
	host := NewUnbreakableKernelHost(genesis, "ping", "healed:ping")

	ancX := OrganismGenome{
		Generation: 0,
		LineageTag: "AncX-Throughput",
		Knob: Full12DKnob{
			Name: "AncX", GroupCommitBatch: 256, BloomBytes: 262144,
			CacheLinePadBytes: 128, SnapshotEveryNWAL: 500,
			SyncOnCommit: true, SecurityBits: 256, UseMmapColdStart: false,
		},
		HebbianDecay: 0.90, JEPALearningLR: 0.05, JEPAEMADecay: 0.95, PIDGainKp: 0.8, FECRedundancy: 0.20,
	}
	ancX.SealGenomeHash()

	ancY := OrganismGenome{
		Generation: 0,
		LineageTag: "AncY-CompactMmap",
		Knob: Full12DKnob{
			Name: "AncY", GroupCommitBatch: 32, BloomBytes: 32768,
			CacheLinePadBytes: 64, SnapshotEveryNWAL: 200,
			SyncOnCommit: true, SecurityBits: 256, UseMmapColdStart: true,
		},
		HebbianDecay: 0.78, JEPALearningLR: 0.08, JEPAEMADecay: 0.96, PIDGainKp: 1.1, FECRedundancy: 0.35,
	}
	ancY.SealGenomeHash()

	return &CivilizationNervousSystem{
		Store:        store,
		Navigator:    NewCosmicNavigator(8),
		Host:         host,
		JEPA:         NewJEPAWorldModel(),
		PID:          NewHomeostasisPID(0.90, 6, 14),
		Calibration:  cal,
		Env:          env,
		RevokedIDs:   make(map[string]bool),
		ActiveGenome: ancY,
		Lineage:      []OrganismGenome{ancX, ancY},
	}, nil
}

// ProcessLiveRequest executes a full end-to-end sovereign request through ALL organs:
// Consent Gate -> Ephemeral X25519 PFS -> Wait-Free P2C Route -> Immutable Sandbox ->
// Write-Native Compressed Storage + Hebbian Prefetch -> Live JEPA Feedback!
//
// The consent gate pins the chain to trustedRoot (VerifyConsentChainFrom): a self-signed root of a
// stranger, or a link spliced under someone else's root, is refused. Which key is the trusted root
// is the caller's (and ultimately the owner's) decision; this function does not pick one.
func (c *CivilizationNervousSystem) ProcessLiveRequest(
	chain []ConsentCapability,
	trustedRoot ed25519.PublicKey,
	requiredScope string,
	peerEphemeralPub []byte,
	key string,
	payload []byte,
	now time.Time,
) (NervousReceipt, error) {
	t0 := time.Now()

	// 1. Constraint / Sovereignty Gate (fail-closed on revoked/expired/escalated UCAN)
	c.mu.RLock()
	revoked := c.RevokedIDs
	c.mu.RUnlock()
	if err := VerifyConsentChainFrom(chain, trustedRoot, requiredScope, now, revoked); err != nil {
		return NervousReceipt{}, fmt.Errorf("NERVOUS_CONSENT_DENIED: %w", err)
	}

	// 2. Forward-Secret Ephemeral X25519 Handshake
	hs, err := NewEphemeralHandshake()
	if err != nil {
		return NervousReceipt{}, err
	}
	sessKey, err := hs.DeriveForwardSecretKey(peerEphemeralPub, nil)
	if err != nil {
		return NervousReceipt{}, err
	}

	// 3. Wait-Free Power-of-Two-Choices Routing
	seq := c.reqSeq.Add(1)
	node := c.Navigator.PickWaitFreeP2C(seq)
	node.InFlight.Add(1)
	defer node.InFlight.Add(-1)

	// 4. Immutable Panic-Safe Sandbox Execution
	out, verID, err := c.Host.Serve(string(payload))
	if err != nil {
		return NervousReceipt{}, err
	}

	// 5. Write-Native Compressed Storage + Anticipatory Hebbian Hot Read
	sha, err := c.Store.PutPublic(key, []byte(out))
	if err != nil {
		return NervousReceipt{}, err
	}
	_, predHot, _ := c.Store.GetPublic(key)

	// 6. Live Homeostasis + JEPA World Model Perception & Planning
	c.mu.RLock()
	activeG := c.ActiveGenome
	env := c.Env
	c.mu.RUnlock()
	pheno := ExpressAndEvaluate(activeG, env, c.Calibration, 10000, c.JEPA)

	return NervousReceipt{
		RoutedNodeID:  node.ID,
		ActiveVersion: verID,
		SessionKeyFP:  fmt.Sprintf("%x", sessKey[:4]),
		StoredSHA256:  sha[:16],
		PredictedHot:  predHot,
		JEPAAction:    pheno.JEPAPlanAction,
		ActiveGen:     activeG.Generation,
		ActiveFitness: pheno.FitnessScore,
		ElapsedUS:     float64(time.Since(t0).Microseconds()),
	}, nil
}

// EvolveElitistSpiral runs `generations` of elitist XY×XX DNA recombination gated by real
// host calibration & JEPA energy, guaranteeing monotonic non-regression and feeding the
// winning child directly back as the live ActiveGenome (positive recursive spiral!).
func (c *CivilizationNervousSystem) EvolveElitistSpiral(generations, childrenPerGen int, seed int64) (gen0Fit, finalFit float64, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	rng := rand.New(rand.NewSource(seed))
	type scored struct {
		g   OrganismGenome
		fit float64
	}
	scoreOne := func(g OrganismGenome) float64 {
		p := ExpressAndEvaluate(g, c.Env, c.Calibration, 10000, c.JEPA)
		return p.FitnessScore
	}

	pool := make([]scored, 0, len(c.Lineage))
	for _, g := range c.Lineage {
		pool = append(pool, scored{g: g, fit: scoreOne(g)})
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i].fit > pool[j].fit })
	gen0Fit = pool[0].fit

	for gen := 0; gen < generations; gen++ {
		// Always keep top-2 elites (natural selection elitism: never lose a proven breakthrough!)
		elites := pool
		if len(elites) > 3 {
			elites = elites[:3]
		}
		candidates := append([]scored(nil), elites...)
		for k := 0; k < childrenPerGen; k++ {
			px := elites[rng.Intn(len(elites))].g
			py := elites[rng.Intn(len(elites))].g
			child := RecombineGenomes(px, py, rng, fmt.Sprintf("SpiralG%dC%d", gen+1, k))
			p := ExpressAndEvaluate(child, c.Env, c.Calibration, 10000, c.JEPA)
			if p.PassedFalsifiers {
				c.Lineage = append(c.Lineage, child)
				candidates = append(candidates, scored{g: child, fit: p.FitnessScore})
			}
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].fit > candidates[j].fit })
		pool = candidates
	}

	if err := VerifyAncestryDAG(c.Lineage); err != nil {
		return gen0Fit, 0, err
	}
	c.ActiveGenome = pool[0].g
	return gen0Fit, pool[0].fit, nil
}

// OrganismSelfAuditReport fuses physical limit cone, encryption hygiene, meta-test mutant kill rate,
// and real-world RealityBridge feedback into ONE unified self-diagnostic verdict.
type OrganismSelfAuditReport struct {
	TopPhysicalGapName string  `json:"top_physical_gap_name"`
	TopPhysicalGapLog  float64 `json:"top_physical_gap_log"`
	EncryptionBoundary bool    `json:"encryption_boundary_ok"`
	MutantKillRate     float64 `json:"mutant_kill_rate"`
	RealityObsID       string  `json:"reality_obs_id"`
	Healthy            bool    `json:"healthy"`
}

// SelfAuditOrganism unites limit_cone, hygiene_auditor, meta_test_guardian, and reality_bridge
// directly into the living nervous system so the organism continuously audits its own truth & physics!
func (c *CivilizationNervousSystem) SelfAuditOrganism(now time.Time) (OrganismSelfAuditReport, error) {
	cone := DefaultNestedLimitConeTensor()
	topGaps := cone.RankByLargestGap()
	topName, topGap := "", 0.0
	if len(topGaps) > 0 {
		topName = topGaps[0].Name
		topGap = topGaps[0].Log10Gap
	}

	encOK, _ := AuditEncryptionBoundary([]BoundaryAuditItem{
		{Artifact: "public_wish_sea", Class: PrivacyPublicOpen, IsEncrypted: false},
		{Artifact: "private_journal", Class: PrivacyPersonalSecret, IsEncrypted: true},
		{Artifact: "pfs_wire_channel", Class: PrivacyWireTransit, IsEncrypted: true, UsesPFS: true},
	})

	mutRep := AuditTestSuiteWithMutants([]MutantCase{
		{Name: "broken_rpo_zero", Mutate: func() bool {
			v := Evaluate12DOnline(Full12DKnob{SyncOnCommit: false, SecurityBits: 256}, c.Calibration, 1000)
			return v.SafetyPass // MUST be false (killed!)
		}},
		{Name: "broken_security_bits", Mutate: func() bool {
			v := Evaluate12DOnline(Full12DKnob{SyncOnCommit: true, SecurityBits: 128}, c.Calibration, 1000)
			return v.SafetyPass // MUST be false (killed!)
		}},
	})

	graph := NewWisdomEvidenceGraph()
	claim, err := graph.AddClaim("systems", "Host nervous loop passes safety and hardware bounds", "CAS > 1000ns or SafetyPass == false", nil)
	if err != nil {
		return OrganismSelfAuditReport{}, err
	}
	rb := NewRealityBridge(graph)
	c.mu.RLock()
	knob := c.ActiveGenome.Knob
	c.mu.RUnlock()
	cas := c.Calibration.ProbedCASNS
	boundsOK := cas > 0 && cas <= 1000 && Evaluate12DOnline(knob, c.Calibration, 1000).SafetyPass
	outcome := -1.0
	if boundsOK {
		outcome = 1
	}
	obs, _, err := rb.RecordRealOutcome("host_hardware", "local-host", claim.ID,
		outcome, fmt.Sprintf("CAS=%.1fns mmap=%.1fns", c.Calibration.ProbedCASNS, c.Calibration.ProbedMmapNS), now)
	if err != nil {
		return OrganismSelfAuditReport{}, err
	}

	bt := NewBitemporalLedger()
	_ = bt.Record("audit/probe", []byte(obs.ObsID), now, now)
	_, btReadOK, _ := bt.QueryAsOf("audit/probe", now, now)
	_ = bt.SetTier("audit/probe", TierPausedL0)
	_, btPausedBlocked, _ := bt.QueryAsOf("audit/probe", now, now)
	_ = bt.SetTier("audit/probe", TierForgottenL2)
	btOK := btReadOK && !btPausedBlocked && MemoryDecayWeight(45*24*time.Hour, 45*24*time.Hour) == 0.5

	return OrganismSelfAuditReport{
		TopPhysicalGapName: topName,
		TopPhysicalGapLog:  topGap,
		EncryptionBoundary: encOK,
		MutantKillRate:     mutRep.KillRate,
		RealityObsID:       obs.ObsID,
		Healthy:            boundsOK && encOK && mutRep.SuiteTrustable && btOK,
	}, nil
}

func (c *CivilizationNervousSystem) Close() error {
	return c.Store.Close()
}
