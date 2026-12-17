package kernel

import (
	"math"
	"sync"
	"testing"
)

func TestJEPARejectsInvalidTransitions(t *testing.T) {
	m := NewJEPAWorldModel()
	x := m.HealthyObs
	for _, a := range []OrganAction{-1, JEPAActionCnt} {
		if !math.IsNaN(m.ObserveTransition(x, x, a)) {
			t.Errorf("invalid action %d accepted", a)
		}
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		y := x
		y[11] = bad
		if !math.IsNaN(m.ObserveTransition(x, y, ActionPrefetchBrain)) || !math.IsNaN(m.ObserveTransition(y, x, ActionHold)) {
			t.Error("invalid transition accepted")
		}
	}
	if m.ActionSamples != [JEPAActionCnt]int{} || m.IsTrained() || m.PredB != NewJEPAWorldModel().PredB {
		t.Errorf("invalid sample changed model, counts=%v", m.ActionSamples)
	}
}

func TestJEPABaselineDriftAndCoverage(t *testing.T) {
	m := NewJEPAWorldModel()
	x := OrganSnapshot{.40, .45, .50, .90, .85, .85, .85, .85}
	y := m.HealthyObs
	probe := x
	probe[0] += .01 // not an observation used for updates
	check := func(want OrganAction, trained bool) {
		t.Helper()
		act, e, reflex, ok := m.PlanWithHonesty(probe)
		t.Logf("samples=%v held_out_action=%d trained=%v", m.ActionSamples, act, ok)
		if ok != trained || reflex || act != want || math.IsNaN(e) || math.IsInf(e, 0) {
			t.Fatalf("got %d %g %t %t want %d trained=%t", act, e, reflex, ok, want, trained)
		}
	}
	check(ActionHold, false)
	for i := 0; i < 50; i++ {
		m.ObserveTransition(x, y, ActionPrefetchBrain)
	}
	check(ActionHold, false) // no observed baseline
	for i := 0; i < 50; i++ {
		m.ObserveTransition(x, x, ActionHold)
	}
	check(ActionPrefetchBrain, true)
	for i := 0; i < 100; i++ {
		m.ObserveTransition(x, y, ActionHold)
		m.ObserveTransition(x, x, ActionPrefetchBrain)
	}
	check(ActionHold, true)
	// Both observed actions perform badly. Unobserved defaults must not win.
	awful := OrganSnapshot{}
	for i := 0; i < 120; i++ {
		m.ObserveTransition(x, awful, ActionHold)
		m.ObserveTransition(x, awful, ActionPrefetchBrain)
	}
	act, _, _, _ := m.PlanWithHonesty(x)
	if m.ActionSamples[act] == 0 {
		t.Errorf("unseen action %d selected", act)
	}
	x[3] = 0.1
	if a, _, r, _ := m.PlanWithHonesty(x); !r || a != ActionAuditImmune {
		t.Fatal("lost emergency reflex")
	}
}

func TestJEPAConcurrentPlanning(t *testing.T) {
	m := NewJEPAWorldModel()
	x := m.HealthyObs
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := 0; k < 100; k++ {
				m.ObserveTransition(x, x, OrganAction(k%2))
				m.PlanWithHonesty(x)
				m.EncodeTarget(x)
				m.PredictLatent(m.EncodeContext(x), ActionHold)
				m.IsTrained()
			}
		}()
	}
	wg.Wait()
	if m.ActionSamples[0] != 200 || m.ActionSamples[1] != 200 {
		t.Fatalf("lost updates %v", m.ActionSamples)
	}
}
