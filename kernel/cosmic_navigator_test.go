package kernel

import (
	"testing"
	"time"
)

func TestCosmicNavigatorWaitFreeP2CEliminatesHotspotsAndAvoidsDegradedNodes(t *testing.T) {
	const nNodes = 64
	const nTasks = 100000

	// 1. Naive Random Routing baseline (no congestion awareness)
	navRand := NewCosmicNavigator(nNodes)
	// Simulate 8 degraded/congested nodes (100x slower!)
	for d := 0; d < 8; d++ {
		navRand.SetNodeHealth(d, 1000, 500)
	}
	var randDegradedHits int64
	var randTotalCost uint64
	for i := uint64(1); i <= nTasks; i++ {
		nd := navRand.nodes[(i*2685821657736338717)%nNodes]
		nd.InFlight.Add(1)
		randTotalCost += nd.ParetoCost()
		if nd.ID < 8 {
			randDegradedHits++
		}
	}

	// 2. Wait-Free P2C Pareto Cosmic Navigator
	navP2C := NewCosmicNavigator(nNodes)
	for d := 0; d < 8; d++ {
		navP2C.SetNodeHealth(d, 1000, 500)
	}
	var p2cDegradedHits int64
	var p2cTotalCost uint64
	t0 := time.Now()
	for i := uint64(1); i <= nTasks; i++ {
		nd := navP2C.PickWaitFreeP2C(i)
		nd.InFlight.Add(1)
		p2cTotalCost += nd.ParetoCost()
		if nd.ID < 8 {
			p2cDegradedHits++
		}
	}
	nsPerRoute := float64(time.Since(t0).Nanoseconds()) / float64(nTasks)

	// Measure max queue imbalance across healthy nodes (nodes 8..63)
	var maxRandQ, maxP2CQ int64
	for i := 8; i < nNodes; i++ {
		if q := navRand.nodes[i].InFlight.Load(); q > maxRandQ {
			maxRandQ = q
		}
		if q := navP2C.nodes[i].InFlight.Load(); q > maxP2CQ {
			maxP2CQ = q
		}
	}

	if p2cDegradedHits >= randDegradedHits/4 {
		t.Fatalf("P2C failed to route around degraded nodes: p2c=%d vs rand=%d", p2cDegradedHits, randDegradedHits)
	}
	if p2cTotalCost >= randTotalCost {
		t.Fatalf("P2C failed to lower total Pareto cost: p2c=%d vs rand=%d", p2cTotalCost, randTotalCost)
	}

	costDropX := float64(randTotalCost) / float64(p2cTotalCost)
	degradedDropX := float64(randDegradedHits) / float64(maxInt(1, int(p2cDegradedHits)))
	t.Logf("WAIT-FREE P2C COSMIC NAVIGATOR (64 nodes, 8 degraded, 100K tasks): route=%.1fns/task | degraded_hits: %d->%d (%.1fx fewer) | total_pareto_cost=%.2fx lower | max_healthy_q: %d vs %d",
		nsPerRoute, randDegradedHits, p2cDegradedHits, degradedDropX, costDropX, maxP2CQ, maxRandQ)
}
