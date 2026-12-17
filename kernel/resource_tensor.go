package kernel

import (
	"sync/atomic"
)

// ResourceTensor captures the whole-system 8-dimensional physical & human cost vector
// (CPU, Memory, Storage Write-Amp, Network, Energy/Power, P99 Tail Latency, Cache Locality, Human Friction).
// Every kernel evolution is judged on the Pareto frontier across ALL 8 dimensions—never just one.
type ResourceTensor struct {
	Label               string  `json:"label"`
	CPUNS               float64 `json:"cpu_ns"`                // compute time per op (ns)
	MemBytes            float64 `json:"mem_bytes"`             // heap allocation per op (B)
	DiskWriteAmp        float64 `json:"disk_write_amp"`        // physical SSD bytes / logical payload bytes (>= 1.0)
	NetBytesPerSync     float64 `json:"net_bytes_per_sync"`    // incremental wire bytes per sync
	EnergyNanoJoules    float64 `json:"energy_nj"`             // estimated silicon energy per op (nJ)
	TailP99ToP50Ratio   float64 `json:"tail_p99_to_p50_ratio"` // tail-latency amplification (>= 1.0; ideal -> 1.0)
	CacheLineContention float64 `json:"cache_line_contention"` // 0.0 = padded/isolated, 1.0 = false-sharing contention
	HumanCognitiveSteps float64 `json:"human_cognitive_steps"` // manual steps required by human (lower is better)
}

// ParetoVerdict reports whether candidate B Pareto-dominates baseline A across all 8 dimensions.
type ParetoVerdict struct {
	Dominates     bool     `json:"dominates"`
	ImprovedDims  []string `json:"improved_dims"`
	RegressedDims []string `json:"regressed_dims"`
	CompositeGain float64  `json:"composite_gain"` // geometric mean speedup/reduction across improved dims
}

// PaddedCounter prevents multi-core L1/L2 CPU cache-line false sharing (128-byte Apple Silicon /
// 64-byte x86 cache-line alignment) so N cores scale linearly without hardware coherency stalls.
type PaddedCounter struct {
	Val atomic.Uint64
	_   [120]byte // pad to full 128-byte Apple Silicon L1 cache line
}
