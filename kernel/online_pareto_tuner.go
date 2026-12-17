package kernel

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

// OnlineCalibration holds real-time hardware constants probed directly on THIS host
// (eliminating static-model Sim-to-Real blind spots across Mac/Linux/Windows/ARM/x86).
type OnlineCalibration struct {
	ProbedCounterNS float64 `json:"probed_counter_ns"` // live 128B padded counter ns/op
	ProbedCASNS     float64 `json:"probed_cas_ns"`     // live lock-free CAS ns/op
	ProbedMmapNS    float64 `json:"probed_mmap_ns"`    // live mmap O(1) lookup ns/op
	ProbedFsyncUS   float64 `json:"probed_fsync_us"`   // live OS SSD fsync us/op
}

// ProbeHostHardwareLive runs a quick (<50ms) live calibration directly on the current host's
// CPU, cache hierarchy, mmap subsystem, and physical disk fsync path.
func ProbeHostHardwareLive(tmpDir string) (OnlineCalibration, error) {
	var cal OnlineCalibration

	// 1. Live L1 padded counter
	var pc PaddedCounter
	const n1 = 100000
	t0 := time.Now()
	for i := 0; i < n1; i++ {
		pc.Val.Add(1)
	}
	cal.ProbedCounterNS = math.Max(0.5, float64(time.Since(t0).Nanoseconds())/float64(n1))

	// 2. Live CAS
	var cas AtomicLeaseCAS
	const n2 = 50000
	t0 = time.Now()
	for i := 0; i < n2; i++ {
		if ep, ok := cas.TryClaim(1); ok {
			cas.Release(ep, 1)
		}
	}
	cal.ProbedCASNS = math.Max(1.0, float64(time.Since(t0).Nanoseconds())/float64(n2*2))

	// 3. Live mmap lookup
	idxPath := filepath.Join(tmpDir, "probe.midx")
	if err := BuildMmapIndexFile(idxPath, []string{"alpha", "beta", "gamma", "xyz_anchor"}); err != nil {
		return cal, err
	}
	idx, err := OpenMmapIndex(idxPath, false)
	if err != nil {
		return cal, err
	}
	const n3 = 50000
	t0 = time.Now()
	for i := 0; i < n3; i++ {
		_, _, _ = idx.LookupZeroCopy("xyz_anchor")
	}
	cal.ProbedMmapNS = math.Max(1.0, float64(time.Since(t0).Nanoseconds())/float64(n3))
	_ = idx.Close()

	// 4. Live physical disk fsync (average of 3 real syncs)
	probeFile := filepath.Join(tmpDir, "fsync_probe.bin")
	f, err := os.OpenFile(probeFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return cal, err
	}
	var payload [4096]byte
	const nSync = 3
	t0 = time.Now()
	for i := 0; i < nSync; i++ {
		if _, err = f.Write(payload[:]); err != nil {
			break
		}
		if err = f.Sync(); err != nil {
			break
		}
	}
	elapsed := time.Since(t0)
	if err = errors.Join(err, f.Close()); err != nil {
		return cal, err
	}
	cal.ProbedFsyncUS = math.Max(10.0, float64(elapsed.Microseconds())/float64(nSync))

	return cal, nil
}

// Full12DKnob is the knob set with safety & persistence controls so the optimizer
// covers security, crash data-loss risk (RPO), disk space, and multi-core scaling.
type Full12DKnob struct {
	Name              string `json:"name"`
	GroupCommitBatch  int    `json:"group_commit_batch"`
	BloomBytes        int    `json:"bloom_bytes"`
	CacheLinePadBytes int    `json:"cache_line_pad_bytes"`
	SnapshotEveryNWAL int    `json:"snapshot_every_n_wal"`
	SyncOnCommit      bool   `json:"sync_on_commit"`      // false => RPO > 0 (HARD REJECTED by safety gate!)
	SecurityBits      int    `json:"security_bits"`       // must be >= 256 (HARD REJECTED if < 256!)
	UseMmapColdStart  bool   `json:"use_mmap_cold_start"` // true => zero-copy mmap cold start
}

// Vector12D captures ALL 12 coupled dimensions (lower is strictly better on all 12):
//
//	[0]  latency_us           (amortized per-op time)
//	[1]  tail_p99_ratio       (tail latency amplification)
//	[2]  ram_kb               (resident RAM + Little's Law queue backlog)
//	[3]  disk_kb              (persistent disk footprint)
//	[4]  write_amp            (SSD physical/logical write amplification)
//	[5]  energy_nj            (silicon + SSD energy per op)
//	[6]  recovery_ms          (cold-start recovery time)
//	[7]  false_pos_rate       (Bloom filter false-positive probability)
//	[8]  security_gap         (max(0, 256 - SecurityBits); hard floor = 0)
//	[9]  crash_rpo_loss       (max lost committed writes on power cut; hard floor = 0)
//	[10] multicore_stall_x    (multi-core contention multiplier; ideal = 1.0)
//	[11] human_friction_ratio (recovery_ms / 16.6ms human perceptual instant budget)
type Vector12D struct {
	Knob       Full12DKnob `json:"knob"`
	Values     [12]float64 `json:"values"`
	SafetyPass bool        `json:"safety_pass"`
	RejectWhy  string      `json:"reject_why,omitempty"`
}

// Evaluate12DOnline evaluates a candidate using LIVE host calibration + lexicographic safety gates.
func Evaluate12DOnline(k Full12DKnob, cal OnlineCalibration, nDocs int) Vector12D {
	out := Vector12D{Knob: k, SafetyPass: true}
	if !k.SyncOnCommit {
		out.SafetyPass = false
		out.RejectWhy = "HARD_GATE_REJECT: SyncOnCommit=false violates zero-data-loss RPO=0"
	} else if k.SecurityBits < 256 {
		out.SafetyPass = false
		out.RejectWhy = fmt.Sprintf("HARD_GATE_REJECT: SecurityBits=%d < 256", k.SecurityBits)
	}

	batch := float64(maxInt(1, k.GroupCommitBatch))
	bloomB := float64(maxInt(1024, k.BloomBytes))
	snapN := float64(maxInt(100, k.SnapshotEveryNWAL))

	stall := 42.0
	if k.CacheLinePadBytes >= 128 {
		stall = 1.0
	} else if k.CacheLinePadBytes >= 64 {
		stall = 1.8
	}

	mBits := bloomB * 8.0
	fpRate := math.Pow(1.0-math.Exp(-2.0*float64(maxInt(1000, nDocs))/mBits), 2.0)
	cachePen := 1.0
	if bloomB > 32768 {
		cachePen = 1.0 + math.Log2(bloomB/32768.0)*0.45
	}

	fsyncCost := cal.ProbedFsyncUS
	if !k.SyncOnCommit {
		fsyncCost = 0.5 // fast but unsafe!
	}
	cpuUS := (cal.ProbedMmapNS + cal.ProbedCASNS*stall*cachePen) / 1000.0
	latencyUS := (fsyncCost / batch) + cpuUS + fpRate*20.0
	tailRatio := 1.05 + 0.015*math.Sqrt(batch) + 0.08*(stall-1.0)
	ramKB := (bloomB / 1024.0) + float64(k.CacheLinePadBytes)*16.0/1024.0 + batch*0.25 + latencyUS*0.005
	diskKB := (bloomB / 1024.0) + float64(nDocs)*0.032 + snapN*0.25
	writeAmp := math.Max(1.0, 4096.0/(batch*256.0)) * (1.0 + 200.0/snapN)
	energyNJ := (fsyncCost * 2500.0 / batch) + cal.ProbedCounterNS*stall*cachePen

	recoveryMS := snapN * 0.0012
	if k.UseMmapColdStart {
		// Zero-copy mmap eliminates JSON deserialization on cold start (~50x faster cold open)
		recoveryMS = math.Max(0.05, recoveryMS/50.0)
	}

	secGap := math.Max(0, float64(256-k.SecurityBits))
	rpoLoss := 0.0
	if !k.SyncOnCommit {
		rpoLoss = batch
	}
	humanFriction := recoveryMS / 16.6

	out.Values = [12]float64{
		round4(latencyUS), round4(tailRatio), round4(ramKB), round4(diskKB),
		round4(writeAmp), round4(energyNJ), round4(recoveryMS), round4(fpRate),
		round4(secGap), round4(rpoLoss), round4(stall), round4(humanFriction),
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func strictlyDominates12D(a, b Vector12D) bool {
	better := false
	for i := 0; i < 12; i++ {
		if a.Values[i] > b.Values[i]+1e-12 {
			return false
		}
		if a.Values[i] < b.Values[i]-1e-12 {
			better = true
		}
	}
	return better
}
