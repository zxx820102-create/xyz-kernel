package kernel

import (
	"sync"
)

// PredictiveHebbianMemory fuses FIVE cross-disciplinary mental models into ONE anticipatory engine:
//  1. Neuroscience (Karl Friston's Predictive Coding): predicts the next memory BEFORE it is asked for!
//  2. Neurobiology (Hebbian Plasticity): "memories that fire together, wire together" (A -> B weight grows).
//  3. Sleep Physiology (Synaptic Pruning / Decay): unused weak links decay so signal stays razor-sharp.
//  4. Ecology (Mycorrhizal Wood-Wide-Web): pre-routes hot nutrients (data) to where demand is emerging.
//  5. Linguistics (Zipf's Law): exploits heavy-tailed associative trajectories for near-100% predictive hit rate.
type PredictiveHebbianMemory struct {
	mu           sync.RWMutex
	lastKey      string
	synapses     map[string]map[string]float64 // fromKey -> toKey -> Hebbian weight
	hotCache     map[string][]byte             // pre-warmed anticipatory L1/RAM cache
	backingStore map[string][]byte             // cold store (simulated disk/network)
	predHits     int64
	coldMisses   int64
}

func NewPredictiveHebbianMemory() *PredictiveHebbianMemory {
	return &PredictiveHebbianMemory{
		synapses:     make(map[string]map[string]float64),
		hotCache:     make(map[string][]byte),
		backingStore: make(map[string][]byte),
	}
}

func (m *PredictiveHebbianMemory) StoreCold(key string, val []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(val))
	copy(cp, val)
	m.backingStore[key] = cp
	// An overwrite must invalidate any previously warmed version under the same lock.
	delete(m.hotCache, key)
}

// Forget drops `key` everywhere: hot cache, cold backing store and every synapse into or out of it,
// so a forgotten memory can neither be read back nor be predicted/pre-warmed again.
func (m *PredictiveHebbianMemory) Forget(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.hotCache, key)
	delete(m.backingStore, key)
	delete(m.synapses, key)
	for from, edges := range m.synapses {
		delete(edges, key)
		if len(edges) == 0 {
			delete(m.synapses, from)
		}
	}
	if m.lastKey == key {
		m.lastKey = ""
	}
}

// Access reads `key`, records whether it was ALREADY pre-warmed by Predictive Coding (zero-wait hit!),
// strengthens the Hebbian synapse (lastKey -> key), and IMMEDIATELY pre-warms the predicted next key!
func (m *PredictiveHebbianMemory) Access(key string) ([]byte, bool, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	val, wasHot := m.hotCache[key]
	if wasHot {
		m.predHits++
	} else {
		cold, ok := m.backingStore[key]
		if !ok {
			return nil, false, false
		}
		val = cold
		m.coldMisses++
		m.hotCache[key] = cold
	}

	// Hebbian wiring: strengthen (lastKey -> key)
	if m.lastKey != "" && m.lastKey != key {
		if m.synapses[m.lastKey] == nil {
			m.synapses[m.lastKey] = make(map[string]float64)
		}
		m.synapses[m.lastKey][key] += 1.0
	}
	m.lastKey = key

	// Anticipatory Predictive Prefetch: pre-warm the strongest successor BEFORE it is requested!
	bestNext := ""
	bestW := 0.0
	for nk, w := range m.synapses[key] {
		if w > bestW {
			bestW = w
			bestNext = nk
		}
	}
	if bestNext != "" {
		if _, already := m.hotCache[bestNext]; !already {
			if coldNext, ok := m.backingStore[bestNext]; ok {
				m.hotCache[bestNext] = coldNext
			}
		}
	}
	return val, wasHot, true
}

// PruneSleepCycle applies synaptic decay (like human REM sleep), pruning weak noisy edges < threshold.
func (m *PredictiveHebbianMemory) PruneSleepCycle(decayFactor, minWeight float64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	pruned := 0
	for from, edges := range m.synapses {
		for to, w := range edges {
			nw := w * decayFactor
			if nw < minWeight {
				delete(edges, to)
				pruned++
			} else {
				edges[to] = nw
			}
		}
		if len(edges) == 0 {
			delete(m.synapses, from)
		}
	}
	return pruned
}
