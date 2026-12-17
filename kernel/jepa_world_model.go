package kernel

import (
	"math"
	"sync"
)

// The fixed projection and action-specific online predictor are a small
// experimental model. Only the predictor is trained. No representation
// collapse prevention, external telemetry or automatic deployment is implied.
const (
	JEPAObsDim    = 16 // 8 vital organ channels + 8 stochastic noise channels
	JEPALatentDim = 6  // compact abstract latent state dimension
	JEPAActionCnt = 6  // 0=Hold, 1=CompactLiver, 2=PrefetchBrain, 3=ThrottleSpikes, 4=ScaleShards, 5=AuditImmune
)

// OrganAction enumerates homeostatic kernel interventions planned by the Prefrontal Cortex.
type OrganAction int

const (
	ActionHold           OrganAction = 0
	ActionCompactLiver   OrganAction = 1 // LSM/WAL compaction & GC relief
	ActionPrefetchBrain  OrganAction = 2 // Hebbian anticipatory pre-warming
	ActionThrottleSpikes OrganAction = 3 // Backpressure & PID damping
	ActionScaleShards    OrganAction = 4 // Horizontal shard expansion
	ActionAuditImmune    OrganAction = 5 // Zero-trust cryptographic & hygiene audit
)

// OrganSnapshot represents the 8 vital body-organ telemetry channels (each normalized in [0, 1],
// where 1.0 is optimal homeostatic health) plus 8 stochastic nuisance/noise channels.
type OrganSnapshot [JEPAObsDim]float64

// LatentVec is a point in the JEPA abstract latent manifold R^6.
type LatentVec [JEPALatentDim]float64

// JEPAWorldModel holds Context Encoder, EMA Target Encoder, Action-Conditioned Predictor,
// and the healthy homeostatic attractor in latent space.
// Use a pointer. Configure exported fields before sharing the model;
// use the methods for concurrent observation and inference.
type JEPAWorldModel struct {
	mu sync.RWMutex
	// Context Encoder weights: LatentDim x ObsDim
	EncW [JEPALatentDim][JEPAObsDim]float64
	EncB [JEPALatentDim]float64

	// EMA Target Encoder weights (stop-gradient, updated via tau*target + (1-tau)*context)
	TargetW [JEPALatentDim][JEPAObsDim]float64
	TargetB [JEPALatentDim]float64

	// Action-Conditioned Latent Predictor: s_hat_{t+1} = s_t + W_a * s_t + b_a
	PredW         [JEPAActionCnt][JEPALatentDim][JEPALatentDim]float64
	PredB         [JEPAActionCnt][JEPALatentDim]float64
	ActionSamples [JEPAActionCnt]int

	// EMA decay (tau, e.g., 0.98) and learning rate
	EMADecay float64
	LR       float64

	// Healthy homeostatic target in observation space & cached latent attractor
	HealthyObs OrganSnapshot
}

// NewJEPAWorldModel constructs a deterministically initialized JEPA world model
// with orthogonal-like projection onto vital organ channels and small initial noise attenuation.
func NewJEPAWorldModel() *JEPAWorldModel {
	m := &JEPAWorldModel{
		EMADecay: 0.95,
		LR:       0.06,
	}
	// Deterministic Xavier-like initialization focused on full 16D input
	for i := 0; i < JEPALatentDim; i++ {
		for j := 0; j < JEPAObsDim; j++ {
			angle := float64((i+1)*(j+3)) * 0.731
			w := 0.25 * math.Sin(angle)
			if j < 8 && j%JEPALatentDim == i {
				w += 0.55 // slight structural prior on organ channels
			}
			m.EncW[i][j] = w
			m.TargetW[i][j] = w
		}
	}
	for i := 0; i < 8; i++ {
		m.HealthyObs[i] = 0.92 // optimal homeostatic setpoint for all 8 organs
	}
	return m
}

func tanhClip(x float64) float64 {
	return math.Tanh(x)
}

// EncodeContext maps raw noisy observation x_t -> abstract latent state s_t via E_theta.
func (m *JEPAWorldModel) EncodeContext(obs OrganSnapshot) LatentVec {
	var out LatentVec
	for i := 0; i < JEPALatentDim; i++ {
		sum := m.EncB[i]
		for j := 0; j < JEPAObsDim; j++ {
			sum += m.EncW[i][j] * obs[j]
		}
		out[i] = tanhClip(sum)
	}
	return out
}

// EncodeTarget maps future observation x_{t+1} -> stable target latent s_{t+1} via EMA E_bar_theta.
func (m *JEPAWorldModel) EncodeTarget(obs OrganSnapshot) LatentVec {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.encodeTarget(obs)
}

func (m *JEPAWorldModel) encodeTarget(obs OrganSnapshot) LatentVec {
	var out LatentVec
	for i := 0; i < JEPALatentDim; i++ {
		sum := m.TargetB[i]
		for j := 0; j < JEPAObsDim; j++ {
			sum += m.TargetW[i][j] * obs[j]
		}
		out[i] = tanhClip(sum)
	}
	return out
}

// PredictLatent runs the residual action-conditioned predictor P_phi(s_t, a_t) -> s_hat_{t+1}.
func (m *JEPAWorldModel) PredictLatent(s LatentVec, action OrganAction) LatentVec {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.predictLatent(s, action)
}

func (m *JEPAWorldModel) predictLatent(s LatentVec, action OrganAction) LatentVec {
	a := int(action)
	if a < 0 || a >= JEPAActionCnt {
		a = 0
	}
	var out LatentVec
	for i := 0; i < JEPALatentDim; i++ {
		delta := m.PredB[a][i]
		for j := 0; j < JEPALatentDim; j++ {
			delta += m.PredW[a][i][j] * s[j]
		}
		out[i] = tanhClip(s[i] + delta)
	}
	return out
}

// LatentEnergy computes squared L2 energy E(a, b) = ||a - b||_2^2 in latent space.
func LatentEnergy(a, b LatentVec) float64 {
	sum := 0.0
	for i := 0; i < JEPALatentDim; i++ {
		d := a[i] - b[i]
		sum += d * d
	}
	return sum
}

// PrefrontalPlanMPC executes dual-hemisphere planning:
//  1. Cerebellum Reflex: if either critical channel drops below 0.25, immediately triggers protective reflex.
//  2. Prefrontal Cortex (JEPA MPC): compares eligible actions in 6D latent space and selects
//     the action whose predicted latent state has minimum energy to the healthy homeostatic attractor.
func (m *JEPAWorldModel) PrefrontalPlanMPC(current OrganSnapshot) (bestAction OrganAction, bestEnergy float64, usedReflex bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.prefrontalPlanMPC(current)
}

func (m *JEPAWorldModel) prefrontalPlanMPC(current OrganSnapshot) (bestAction OrganAction, bestEnergy float64, usedReflex bool) {
	// Cerebellum fast reflex for acute organ distress
	if current[3] < 0.25 { // Immune/security breach reflex
		return ActionAuditImmune, 0, true
	}
	if current[2] < 0.25 { // Liver GC/compaction emergency reflex
		return ActionCompactLiver, 0, true
	}

	sCur := m.EncodeContext(current)
	sGoal := m.encodeTarget(m.HealthyObs)

	bestAction = ActionHold
	bestEnergy = math.MaxFloat64
	for a := 0; a < JEPAActionCnt; a++ {
		// Compare observed interventions against an observed baseline only.
		if a != int(ActionHold) && (m.ActionSamples[ActionHold] == 0 || m.ActionSamples[a] == 0) {
			continue
		}
		sNext := m.predictLatent(sCur, OrganAction(a))
		e := LatentEnergy(sNext, sGoal)
		if e < bestEnergy {
			bestEnergy = e
			bestAction = OrganAction(a)
		}
	}
	return bestAction, bestEnergy, false
}

// IsTrained indicates coverage of Hold plus at least one other action.
// It says nothing about provenance, generalization or evidence of benefit.
func (m *JEPAWorldModel) IsTrained() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.isTrained()
}

func (m *JEPAWorldModel) isTrained() bool {
	seen := 0
	for _, n := range m.ActionSamples {
		if n > 0 {
			seen++
		}
	}
	return m.ActionSamples[ActionHold] > 0 && seen >= 2
}

// ObserveTransition performs one online SGD update of the action-conditioned predictor P_phi
// on a caller-supplied transition and advances the EMA target encoder.
// Returns NaN without mutating the model for invalid actions or non-finite inputs.
func (m *JEPAWorldModel) ObserveTransition(prevObs, nextObs OrganSnapshot, action OrganAction) float64 {
	a := int(action)
	if a < 0 || a >= JEPAActionCnt || !validObservation(prevObs) || !validObservation(nextObs) {
		return math.NaN()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if math.IsNaN(m.LR) || math.IsInf(m.LR, 0) || math.IsNaN(m.EMADecay) {
		return math.NaN()
	}
	sCur := m.EncodeContext(prevObs)
	sTgt := m.encodeTarget(nextObs)
	sPred := m.predictLatent(sCur, action)
	errVal := LatentEnergy(sPred, sTgt)
	if math.IsNaN(errVal) || math.IsInf(errVal, 0) {
		return math.NaN()
	}

	lr := m.LR
	if lr <= 0 {
		lr = 0.06
	}
	for i := 0; i < JEPALatentDim; i++ {
		diff := sPred[i] - sTgt[i]
		dTanh := 1.0 - sPred[i]*sPred[i]
		grad := 2.0 * diff * dTanh
		m.PredB[a][i] -= lr * grad
		for j := 0; j < JEPALatentDim; j++ {
			m.PredW[a][i][j] -= lr * grad * sCur[j]
		}
	}
	tau := m.EMADecay
	if tau <= 0 || tau >= 1 {
		tau = 0.95
	}
	for i := 0; i < JEPALatentDim; i++ {
		m.TargetB[i] = tau*m.TargetB[i] + (1-tau)*m.EncB[i]
		for j := 0; j < JEPAObsDim; j++ {
			m.TargetW[i][j] = tau*m.TargetW[i][j] + (1-tau)*m.EncW[i][j]
		}
	}
	m.ActionSamples[a]++
	return errVal
}

// PlanWithHonesty runs PrefrontalPlanMPC and explicitly reports whether the predictor has been trained.
func (m *JEPAWorldModel) PlanWithHonesty(current OrganSnapshot) (OrganAction, float64, bool, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	act, energy, reflex := m.prefrontalPlanMPC(current)
	return act, energy, reflex, m.isTrained()
}

func validObservation(s OrganSnapshot) bool {
	for _, v := range s {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
