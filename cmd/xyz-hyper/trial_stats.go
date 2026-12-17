package main

import (
	"math"
	"sort"
)

// 盲测的统计部分：只用标准库，固定种子（复用 sim 的 splitmix64），同种子同输出。
// 置换检验：把两组分数混在一起反复重新随机切分，看"差值这么大"在纯运气下有多常见。

func trialMean(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

// trialShuffle is an in-place Fisher-Yates shuffle driven by the fixed-seed generator.
func trialShuffle(r *simRNG, x []float64) {
	for i := len(x) - 1; i > 0; i-- {
		j := r.intn(i + 1)
		x[i], x[j] = x[j], x[i]
	}
}

// trialPermP returns the observed mean difference (g1-g2) and the two-sided permutation
// p-value (b+1)/(perms+1), so a p of exactly 0 is never reported.
func trialPermP(g1, g2 []float64, perms int, seed uint64) (obs, p float64) {
	n1 := len(g1)
	pool := append(append([]float64{}, g1...), g2...)
	total := 0.0
	for _, v := range pool {
		total += v
	}
	obs = trialMean(g1) - trialMean(g2)
	r := &simRNG{s: seed}
	hits := 0
	tol := 1e-12 * (1 + math.Abs(obs))
	for i := 0; i < perms; i++ {
		trialShuffle(r, pool)
		s1 := 0.0
		for _, v := range pool[:n1] {
			s1 += v
		}
		d := s1/float64(n1) - (total-s1)/float64(len(pool)-n1)
		if math.Abs(d) >= math.Abs(obs)-tol {
			hits++
		}
	}
	return obs, float64(hits+1) / float64(perms+1)
}

func trialResample(r *simRNG, x []float64) float64 {
	s := 0.0
	for range x {
		s += x[r.intn(len(x))]
	}
	return s / float64(len(x))
}

// trialBootCI is a 95% percentile-bootstrap interval for the mean difference g1-g2.
func trialBootCI(g1, g2 []float64, reps int, seed uint64) (lo, hi float64) {
	r := &simRNG{s: seed ^ 0xA5A5A5A5DEADBEEF}
	d := make([]float64, reps)
	for i := range d {
		d[i] = trialResample(r, g1) - trialResample(r, g2)
	}
	sort.Float64s(d)
	return d[int(0.025*float64(reps-1))], d[int(math.Ceil(0.975*float64(reps-1)))]
}

// trialMinTwoSidedP is the smallest p the exact permutation test could ever give for
// group sizes n1,n2: 2 / C(n1+n2, n1). Capped so big samples never overflow.
func trialMinTwoSidedP(n1, n2 int) float64 {
	if n2 < n1 {
		n1, n2 = n2, n1
	}
	c := 1.0
	for i := 1; i <= n1; i++ {
		c = c * float64(n2+i) / float64(i)
		if c > 1e12 {
			return 0
		}
	}
	return 2 / c
}

// trialInput is everything the decision needs, by label only (never by arm).
type trialInput struct {
	G1, G2      []float64
	T1, T2      []float64 // A/A twin pair; both nil when the trial has no A/A control
	Alpha       float64
	MinEffect   float64
	LowerIsBetr bool
	Perms       int
	Seed        uint64
}

type trialResult struct {
	Verdict         string // INSUFFICIENT | NO_DIFF_NOISE | NO_DIFF | WIN
	Diff, P, Lo, Hi float64
	HasAA           bool
	AADiff, AAP     float64
	WinnerIsG1      bool
	Note            string
}

func trialDecide(in trialInput) trialResult {
	res := trialResult{HasAA: in.T1 != nil}
	if trialMinTwoSidedP(len(in.G1), len(in.G2)) > in.Alpha {
		res.Verdict, res.Note = "INSUFFICIENT", "不够判：样本太少，哪怕差到极致，置换检验也给不出小于 alpha 的 p"
		return res
	}
	res.Diff, res.P = trialPermP(in.G1, in.G2, in.Perms, in.Seed)
	res.Lo, res.Hi = trialBootCI(in.G1, in.G2, in.Perms, in.Seed)
	if res.HasAA {
		res.AADiff, res.AAP = trialPermP(in.T1, in.T2, in.Perms, in.Seed+1)
	}
	switch {
	case res.HasAA && math.Abs(res.Diff) <= math.Abs(res.AADiff):
		res.Verdict, res.Note = "NO_DIFF_NOISE", "差别小于噪声＝没差别：A/B 的差不比 A/A（两边其实一样）的差大"
	case res.P >= in.Alpha || math.Abs(res.Diff) < in.MinEffect:
		res.Verdict, res.Note = "NO_DIFF", "没判出差别：p 不够小，或差值没到预注册的最小有意义差"
	default:
		res.Verdict = "WIN"
		res.WinnerIsG1 = (res.Diff > 0) != in.LowerIsBetr
		res.Note = "按预注册规则判出胜者（只是对软件/界面/文字的偏好，不是疗效）"
	}
	return res
}
