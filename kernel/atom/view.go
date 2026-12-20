package atom

import (
	"strings"
	"time"
)

// ViewOptions controls calm, context-aware distillation over an Atom set.
type ViewOptions struct {
	Where        string
	MaxItems     int
	Now          time.Time
	MaxAge       time.Duration
	MinReviewers int
	Viewer       string // who is looking; atoms are shown only when VisibleTo(Viewer, Now)
}

// ForkGroup preserves honest disagreements (same From+Relation, distinct To) side-by-side.
// Branches holds only atoms that are also surfaced; Total counts every branch that passed the filters.
type ForkGroup struct {
	From     string `json:"from"`
	Relation string `json:"relation"`
	Branches []Atom `json:"branches"`
	Total    int    `json:"total"`
}

// ViewResult holds bounded surfaced atoms plus explicit side-by-side forks.
type ViewResult struct {
	Surfaced []Atom      `json:"surfaced"`
	Forks    []ForkGroup `json:"forks,omitempty"`
	Omitted  int         `json:"omitted"`
	Hidden   int         `json:"hidden"` // not visible to Viewer: no consent, not a party/recipient, or retention closed
}

func bondRank(b string) int {
	switch b {
	case "强键":
		return 3
	case "弱键":
		return 2
	default:
		return 1
	}
}

// DistillView implements wisdom compression & restraint:
// (1) shows only atoms visible to opts.Viewer whose retention is open (counted in Hidden otherwise);
// (2) keeps universal 物理因果/数学推导 事实 across all Where contexts while scoping the rest to opts.Where;
// (3) ranks by effective bond strength and caps every returned atom (Surfaced and fork branches together)
// to opts.MaxItems (default 5); forks list their surfaced branches and the full Total.
func DistillView(atoms []Atom, opts ViewOptions) ViewResult {
	where := strings.TrimSpace(opts.Where)
	limit := opts.MaxItems
	if limit <= 0 {
		limit = 5
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var res ViewResult
	type ranked struct {
		a    Atom
		rank int
	}
	var kept []ranked
	for _, a := range atoms {
		if a.Validate() != nil {
			continue
		}
		if !a.VisibleTo(opts.Viewer, now) {
			res.Hidden++
			continue
		}
		universal := (a.Relation == "物理因果" || a.Relation == "数学推导") && a.Nature == "事实"
		if !universal && where != "" && a.Where != "" && a.Where != where {
			continue
		}
		kept = append(kept, ranked{a, bondRank(a.EffectiveBondStrength(now, opts.MaxAge, opts.MinReviewers))})
	}
	// Stable priority order: 强键 > 弱键 > 氢键.
	for i := 1; i < len(kept); i++ {
		for j := i; j > 0 && kept[j-1].rank < kept[j].rank; j-- {
			kept[j-1], kept[j] = kept[j], kept[j-1]
		}
	}
	n := len(kept)
	if n > limit {
		res.Omitted, n = n-limit, limit
	}
	for _, k := range kept[:n] {
		res.Surfaced = append(res.Surfaced, k.a)
	}
	type key struct{ from, rel string }
	tos, total, shown := map[key]map[string]bool{}, map[key]int{}, map[key][]Atom{}
	var order []key
	for i, k := range kept {
		g := key{k.a.From, k.a.Relation}
		if tos[g] == nil {
			tos[g] = map[string]bool{}
			order = append(order, g)
		}
		tos[g][k.a.To] = true
		total[g]++
		if i < n {
			shown[g] = append(shown[g], k.a)
		}
	}
	for _, g := range order {
		if len(tos[g]) > 1 {
			res.Forks = append(res.Forks, ForkGroup{From: g.from, Relation: g.rel, Branches: shown[g], Total: total[g]})
		}
	}
	return res
}
