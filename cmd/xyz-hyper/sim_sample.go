package main

import (
	"fmt"
	"math"
)

// simRNG is a tiny splitmix64 generator: fully specified here, so the same seed gives the
// same stream on every Go version and every platform (math/rand makes no such promise).
type simRNG struct{ s uint64 }

func (r *simRNG) next() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// float returns a value in [0,1).
func (r *simRNG) float() float64 { return float64(r.next()>>11) / (1 << 53) }

// intn returns a value in [0,n); n must be > 0.
func (r *simRNG) intn(n int) int { return int(r.next() % uint64(n)) }

// perm returns a Fisher-Yates permutation of 0..n-1.
func (r *simRNG) perm(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := r.intn(i + 1)
		p[i], p[j] = p[j], p[i]
	}
	return p
}

// strata returns n stratified uniforms: one per 1/n slice, handed out in random order
// (Latin-hypercube style), so each dimension's marginal is covered evenly.
func (r *simRNG) strata(n int) []float64 {
	p := r.perm(n)
	u := make([]float64, n)
	for i := range u {
		u[i] = (float64(p[i]) + r.float()) / float64(n)
	}
	return u
}

// simPerson is one simulated person: identity, weight, and one real, doable goal.
type simPerson struct {
	ID            string   `json:"id"`
	Role          string   `json:"role"`
	AgeBand       string   `json:"age_band"`
	Region        string   `json:"region"`
	MotherTongue  string   `json:"mother_tongue"`
	Literacy      string   `json:"literacy"`
	Device        string   `json:"device_network"`
	Body          string   `json:"body_cognition"`
	Weight        float64  `json:"weight"`
	Represents    int64    `json:"represents_people"`
	CanReadSource bool     `json:"can_read_source"`
	Companion     string   `json:"companion,omitempty"`
	Allowed       string   `json:"allowed_resources"`
	Notes         []string `json:"notes,omitempty"`
	Goal          string   `json:"goal"`
	GoalRef       string   `json:"goal_ref"`
}

// pickRow maps u in [0,1) onto the rows that pass ok, by midpoint weight.
func pickRow(rows []simRow, u float64, ok func(simRow) bool) (simRow, error) {
	total := 0.0
	for _, r := range rows {
		if ok(r) {
			total += r.Mid()
		}
	}
	if total <= 0 {
		return simRow{}, fmt.Errorf("no eligible category (check sim/population.tsv scopes)")
	}
	target, acc := u*total, 0.0
	var last simRow
	for _, r := range rows {
		if !ok(r) {
			continue
		}
		last = r
		if acc += r.Mid(); target < acc {
			return r, nil
		}
	}
	return last, nil
}

// pickBy maps u onto the sample_pct column (used only for the relation dimension).
func pickBySample(rows []simRow, u float64) simRow {
	total := 0.0
	for _, r := range rows {
		total += r.SamplePct
	}
	target, acc := u*total, 0.0
	for _, r := range rows {
		if acc += r.SamplePct; target < acc {
			return r
		}
	}
	return rows[len(rows)-1]
}

// assignRoles uses systematic sampling on sample_pct (every role gets floor(n*share)
// slots for sure) and shuffles the slots.
func assignRoles(rng *simRNG, rows []simRow, n int) []simRow {
	start := rng.float()
	out := make([]simRow, n)
	for k := 0; k < n; k++ {
		out[k] = pickBySample(rows, (float64(k)+start)/float64(n))
	}
	p := rng.perm(n)
	shuffled := make([]simRow, n)
	for i := range p {
		shuffled[i] = out[p[i]]
	}
	return shuffled
}

// SampleWave draws n simulated people from pop with a fixed seed. Same (seed, n, files)
// gives byte-identical output.
func SampleWave(root string, pop *simPop, seed int64, n int) ([]simPerson, error) {
	if pop == nil {
		return nil, fmt.Errorf("SampleWave: population table not loaded (nil *simPop)")
	}
	rng := &simRNG{s: uint64(seed)}
	roles := assignRoles(rng, pop.ByDim["relation"], n)
	cols := map[string][]float64{}
	for _, d := range []string{"age_band", "region", "mother_tongue", "literacy", "device_network", "body_cognition"} {
		cols[d] = rng.strata(n)
	}
	tasks := loadOpenTasks(root + "/TASKS.json")
	people := make([]simPerson, n)
	for i := range people {
		p, err := drawPerson(pop, roles[i], cols, i)
		if err != nil {
			return nil, err
		}
		p.ID = fmt.Sprintf("S%d-%02d", seed, i+1)
		p.Goal, p.GoalRef = buildGoal(&p, tasks, rng)
		people[i] = p
	}
	applyWeights(pop, roles, people)
	return people, nil
}

// drawPerson fills the six non-role dimensions, respecting the role's rules.
func drawPerson(pop *simPop, role simRow, cols map[string][]float64, i int) (simPerson, error) {
	rule := simRules[role.Cat]
	p := simPerson{Role: role.Cat, CanReadSource: rule.CanCode}
	in := func(allowed []string) func(simRow) bool {
		return func(r simRow) bool { return allowed == nil || containsStr(allowed, r.Cat) }
	}
	age, err := pickRow(pop.ByDim["age_band"], cols["age_band"][i], in(rule.Ages))
	if err != nil {
		return p, err
	}
	reg, err := pickRow(pop.ByDim["region"], cols["region"][i], in(nil))
	if err != nil {
		return p, err
	}
	tongue, err := pickRow(pop.ByDim["mother_tongue"], cols["mother_tongue"][i], func(r simRow) bool { return r.inScope(reg.Cat) })
	if err != nil {
		return p, err
	}
	lit, err := pickRow(pop.ByDim["literacy"], cols["literacy"][i], literacyFilter(age.Cat, rule))
	if err != nil {
		return p, err
	}
	dev, err := pickRow(pop.ByDim["device_network"], cols["device_network"][i], deviceFilter(rule, lit.Cat))
	if err != nil {
		return p, err
	}
	body, err := pickRow(pop.ByDim["body_cognition"], cols["body_cognition"][i], in(nil))
	if err != nil {
		return p, err
	}
	p.AgeBand, p.Region, p.MotherTongue, p.Literacy, p.Device, p.Body = age.Cat, reg.Cat, tongue.Cat, lit.Cat, dev.Cat, body.Cat
	return p, nil
}

// literacyFilter: minors always get the "in development" row; adults get the adult rows
// (professional roles only the fluent one).
func literacyFilter(age string, rule simRule) func(simRow) bool {
	return func(r simRow) bool {
		minor := r.Cat == simLitMinor
		if age == simAge014 || age == simAge1517 {
			return minor
		}
		if minor {
			return false
		}
		return !rule.NeedFluent || r.Cat == simLitFluent
	}
}

// deviceFilter keeps the role's devices; someone who cannot read does not own a PC with
// stable broadband in this simulation.
func deviceFilter(rule simRule, literacy string) func(simRow) bool {
	return func(r simRow) bool {
		if literacy == simLitNone && r.Cat == simDevPC {
			return false
		}
		return rule.Devices == nil || containsStr(rule.Devices, r.Cat)
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// applyWeights post-stratifies on role: each person carries the role's population share
// divided by how many people of that role were drawn; weights sum to 1 over the wave.
func applyWeights(pop *simPop, roles []simRow, people []simPerson) {
	count := map[string]int{}
	for _, r := range roles {
		count[r.Cat]++
	}
	total := 0.0
	raw := make([]float64, len(people))
	for i, r := range roles {
		raw[i] = r.Mid() / float64(count[r.Cat])
		total += raw[i]
	}
	for i := range people {
		w := raw[i] / total
		people[i].Weight = math.Round(w*1e6) / 1e6
		people[i].Represents = int64(math.Round(w*pop.WorldTotal/1e3)) * 1000
	}
}
