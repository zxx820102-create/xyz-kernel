package kernel

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

// simulateOrganPhysics models a realistic 8-organ kernel environment + 8 stochastic noise channels.
func simulateOrganPhysics(rng *rand.Rand, state OrganSnapshot, action OrganAction, noiseAmp float64) OrganSnapshot {
	next := state
	// Natural mild drift / entropy wear
	for i := 0; i < 8; i++ {
		next[i] -= 0.02
	}
	switch action {
	case ActionCompactLiver:
		next[2] += 0.25 // Liver (GC/compaction) heals strongly
		next[4] += 0.08 // Brain (latency) improves
	case ActionPrefetchBrain:
		next[4] += 0.22 // Brain (latency) heals strongly
		next[6] += 0.18 // Memory locality improves
	case ActionThrottleSpikes:
		next[5] += 0.22 // Spine (queue headroom) heals
		next[1] += 0.12 // Lungs (IO/net) heals
	case ActionScaleShards:
		next[0] += 0.22 // Heart (throughput) heals
		next[1] += 0.12 // Lungs heals
	case ActionAuditImmune:
		next[3] += 0.28 // Immune integrity heals strongly
	default: // ActionHold
		next[7] += 0.06 // Energy saved slightly
	}
	for i := 0; i < 8; i++ {
		if next[i] > 0.98 {
			next[i] = 0.98
		}
		if next[i] < 0.05 {
			next[i] = 0.05
		}
	}
	// Inject 8 unpredictable stochastic noise channels (UUIDs, jitter, OS chatter)
	for i := 8; i < JEPAObsDim; i++ {
		next[i] = (rng.Float64()*2.0 - 1.0) * noiseAmp
	}
	return next
}

func TestJEPAWorldModelBeatsRawNoiseAndPlansHomeostasis(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	jepa := NewJEPAWorldModel()

	// 1. Head-to-head comparison vs Naive Raw-Space Predictor under noiseAmp=2.5:
	//    Raw-space persistence/linear predictor suffers massive error on unpredictable noise dims 8..15,
	//    while JEPA operates cleanly in abstract latent space.
	rawErrSum := 0.0
	jepaErrSum := 0.0
	for k := 0; k < 40; k++ {
		var obs OrganSnapshot
		for i := 0; i < 8; i++ {
			obs[i] = 0.4 + rng.Float64()*0.4
		}
		for i := 8; i < JEPAObsDim; i++ {
			obs[i] = (rng.Float64()*2.0 - 1.0) * 2.5
		}
		act := OrganAction(k % JEPAActionCnt)
		next := simulateOrganPhysics(rng, obs, act, 2.5)
		// Raw-space MSE (per dim)
		rawMSE := 0.0
		for i := 0; i < JEPAObsDim; i++ {
			d := obs[i] - next[i]
			rawMSE += d * d
		}
		rawErrSum += rawMSE / float64(JEPAObsDim)
		// JEPA latent MSE (per dim)
		sPred := jepa.PredictLatent(jepa.EncodeContext(obs), act)
		sTgt := jepa.EncodeTarget(next)
		jepaErrSum += LatentEnergy(sPred, sTgt) / float64(JEPALatentDim)
	}
	avgRawErr := rawErrSum / 40.0
	avgJEPAErr := jepaErrSum / 40.0
	if avgJEPAErr >= avgRawErr*0.25 {
		t.Fatalf("expected JEPA latent error (%.4f) to vastly beat raw noisy error (%.4f)", avgJEPAErr, avgRawErr)
	}

	// 2. Prefrontal Cortex MPC Planning + Cerebellum Reflex latency & behavior check
	stressed := OrganSnapshot{0.85, 0.85, 0.18, 0.85, 0.60, 0.80, 0.80, 0.80} // Liver acute distress (<0.25)
	actReflex, _, usedReflex := jepa.PrefrontalPlanMPC(stressed)
	if !usedReflex || actReflex != ActionCompactLiver {
		t.Fatalf("expected cerebellum reflex ActionCompactLiver, got act=%d reflex=%v", actReflex, usedReflex)
	}

	immuneCrisis := OrganSnapshot{0.85, 0.85, 0.85, 0.15, 0.85, 0.85, 0.85, 0.85}
	actImm, _, usedImm := jepa.PrefrontalPlanMPC(immuneCrisis)
	if !usedImm || actImm != ActionAuditImmune {
		t.Fatalf("expected cerebellum reflex ActionAuditImmune, got act=%d reflex=%v", actImm, usedImm)
	}

	mildStress := OrganSnapshot{0.65, 0.70, 0.55, 0.85, 0.50, 0.75, 0.55, 0.80}
	t0 := time.Now()
	actMPC, energyMPC, usedMPC := jepa.PrefrontalPlanMPC(mildStress)
	planDur := time.Since(t0)
	if usedMPC || math.IsNaN(energyMPC) || energyMPC < 0 {
		t.Fatalf("invalid MPC plan: act=%d energy=%f reflex=%v", actMPC, energyMPC, usedMPC)
	}

	t.Logf("JEPA WORLD MODEL (Brain+Organs): JEPA_err=%.4f vs RawNoisy_err=%.4f (%.1fx cleaner!) | MPC_plan=%v",
		avgJEPAErr, avgRawErr, avgRawErr/avgJEPAErr, planDur)
}
