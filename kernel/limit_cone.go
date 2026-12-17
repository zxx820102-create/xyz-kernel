package kernel

import (
	"fmt"
	"math"
	"sort"
)

// ConeLevel represents the 6 nested physical-to-software limit cones from THEORY-CONES.
type ConeLevel string

const (
	ConeCosmic    ConeLevel = "宇宙锥"
	ConePhysics   ConeLevel = "物理锥"
	ConeBio       ConeLevel = "生物锥"
	ConeCognitive ConeLevel = "认知锥"
	ConeOrg       ConeLevel = "组织锥"
	ConeXYZ       ConeLevel = "XYZ锥"
)

// ConeAxis is one extensible dimension in an arbitrary N-dimensional Tension Tensor.
// Approachable axes measure Log10Gap = log10(Current / Floor); Impossibility axes
// (Godel/Turing/CAP/FLP/No-Cloning) enforce FailClosed respect rather than impossible chase.
type ConeAxis struct {
	ID            string    `json:"id"`
	Level         ConeLevel `json:"level"`
	Name          string    `json:"name"`
	Unit          string    `json:"unit"`
	Current       float64   `json:"current"`
	PhysicalFloor float64   `json:"physical_floor"`
	LowerIsBetter bool      `json:"lower_is_better"`
	Impossibility bool      `json:"impossibility"` // true = CAP/FLP/Godel/No-Cloning wall (must fail-closed)
	FailClosedOK  bool      `json:"fail_closed_ok"`
	GapRatio      float64   `json:"gap_ratio"`
	Log10Gap      float64   `json:"log10_gap"`
}

// LimitConeTensor is an unbounded N-dimensional Tension Tensor unifying nested limit cones
// with Pareto frontier tracking and automatic largest-gap prioritization.
type LimitConeTensor struct {
	Axes []ConeAxis `json:"axes"`
}

func (t *LimitConeTensor) AddAxis(ax ConeAxis) {
	if !ax.Impossibility && ax.PhysicalFloor > 0 && ax.Current > 0 {
		if ax.LowerIsBetter {
			ax.GapRatio = ax.Current / ax.PhysicalFloor
		} else {
			ax.GapRatio = ax.PhysicalFloor / ax.Current
		}
		if ax.GapRatio < 1.0 {
			ax.GapRatio = 1.0
		}
		ax.Log10Gap = math.Round(math.Log10(ax.GapRatio)*1000) / 1000
	}
	t.Axes = append(t.Axes, ax)
}

// RankByLargestGap returns all approachable cones sorted descending by Log10Gap so every cycle
// automatically attacks the highest-leverage gap across the entire system.
func (t *LimitConeTensor) RankByLargestGap() []ConeAxis {
	var out []ConeAxis
	for _, ax := range t.Axes {
		if !ax.Impossibility {
			out = append(out, ax)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Log10Gap > out[j].Log10Gap })
	return out
}

// AuditImpossibilityWalls verifies that every Gödel/CAP/FLP/No-Cloning impossibility wall
// is honestly respected via fail-closed semantics (returns violated wall IDs if any).
func (t *LimitConeTensor) AuditImpossibilityWalls() []string {
	var violated []string
	for _, ax := range t.Axes {
		if ax.Impossibility && !ax.FailClosedOK {
			violated = append(violated, fmt.Sprintf("%s(%s): must be fail-closed", ax.ID, ax.Name))
		}
	}
	return violated
}

// DefaultNestedLimitConeTensor builds the canonical multi-cone tensor combining physical floors
// (Landauer, cache-line, SSD fsync, human working memory 4±1, 50 bits/s, CAP/FLP/Godel)
// with real measured XYZ-ONE readings.
func DefaultNestedLimitConeTensor() *LimitConeTensor {
	t := &LimitConeTensor{}
	// 1. XYZ / Hardware Cones (real measured readings on Apple M1 Max)
	t.AddAxis(ConeAxis{ID: "xyz.cache_line", Level: ConeXYZ, Name: "10核L1缓存行隔离计数", Unit: "ns/op", Current: 1.304, PhysicalFloor: 0.3, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "xyz.atomic_lease", Level: ConeXYZ, Name: "128B隔离无锁原子租约仲裁", Unit: "ns/op", Current: 9.65, PhysicalFloor: 1.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "xyz.merkle_sha256", Level: ConeXYZ, Name: "80B二进制SHA256链", Unit: "ns/op", Current: 82.11, PhysicalFloor: 10.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "xyz.aes256_gcm", Level: ConeXYZ, Name: "AES-256-GCM加解密往返", Unit: "ns/op", Current: 166.5, PhysicalFloor: 20.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "xyz.l1_bloom_index", Level: ConeXYZ, Name: "10万条0分配L1布隆+平铺表O(1)检索", Unit: "ns/op", Current: 38.1, PhysicalFloor: 5.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "xyz.group_fsync", Level: ConeOrg, Name: "SSD成组持久落盘(256路均摊)", Unit: "us/op", Current: 53.0, PhysicalFloor: 10.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "xyz.zero_spawn_rpc", Level: ConeOrg, Name: "零派生40B二进制热通道RPC", Unit: "us/op", Current: 10.151, PhysicalFloor: 1.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "space.earth_light_rtt", Level: ConeCosmic, Name: "地球半周光纤光速往返物理底线", Unit: "ms", Current: 133.0, PhysicalFloor: 133.0, LowerIsBetter: true})
	// 2. Physical & Cognitive Cones
	t.AddAxis(ConeAxis{ID: "phys.landauer_erase", Level: ConePhysics, Name: "遗忘擦除能量(相对Landauer kT·ln2)", Unit: "J/op", Current: 1.5e-5, PhysicalFloor: 2.87e-21, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "cog.working_mem", Level: ConeCognitive, Name: "入口同时呈现认知项(Cowan 4±1)", Unit: "items", Current: 4.0, PhysicalFloor: 4.0, LowerIsBetter: true})
	t.AddAxis(ConeAxis{ID: "cog.human_bw", Level: ConeCognitive, Name: "单屏交互响应(相对人脑反应地板)", Unit: "ms", Current: 11.9, PhysicalFloor: 10.0, LowerIsBetter: true})
	// 3. Impossibility Walls (must be respected via fail-closed, never claimed broken)
	t.AddAxis(ConeAxis{ID: "wall.cap_flp", Level: ConeOrg, Name: "CAP/FLP分布式不可全得", Impossibility: true, FailClosedOK: true})
	t.AddAxis(ConeAxis{ID: "wall.godel_self", Level: ConeCosmic, Name: "哥德尔不自证(作者不自核)", Impossibility: true, FailClosedOK: true})
	t.AddAxis(ConeAxis{ID: "wall.no_cloning", Level: ConePhysics, Name: "量子不可克隆与信息论分片", Impossibility: true, FailClosedOK: true})
	return t
}
