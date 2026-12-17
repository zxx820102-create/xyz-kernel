package kernel

import (
	"math"
	"testing"
	"time"
)

func TestAuditEnforcesDeclaredBounds(t *testing.T) {
	for _, tc := range []struct {
		ns            float64
		sync, healthy bool
	}{{10, true, true}, {1000, true, true}, {1001, true, false}, {100000, true, false}, {0, true, false}, {math.NaN(), true, false}, {10, false, false}} {
		c := CivilizationNervousSystem{Calibration: OnlineCalibration{ProbedCASNS: tc.ns, ProbedMmapNS: 32}, ActiveGenome: OrganismGenome{Knob: Full12DKnob{SecurityBits: 256, SyncOnCommit: tc.sync}}}
		a, err := c.SelfAuditOrganism(time.Unix(2, 0))
		if err != nil || a.Healthy != tc.healthy {
			t.Errorf("case %+v result %+v err %v", tc, a, err)
		}
	}
}
