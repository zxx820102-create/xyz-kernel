package chain

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type CutDetail struct {
	Key
	From, To, Target string
	Mya              *float64
	LostSteps        int
	LostNodes        []string
}

type CutReport struct {
	Query
	Cuts []CutDetail
}

func (r row) age() *float64 {
	v, err := strconv.ParseFloat(trim(r.fields[6]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

// Cuts counts the removed step itself, including when only a leaf is lost.
func (t *Table) Cuts(mode string, minSteps int) (CutReport, error) {
	if minSteps < 0 {
		return CutReport{}, errors.New("丢步下限不能为负")
	}
	g, q, err := t.selectGraph(mode)
	if err != nil {
		return CutReport{}, err
	}
	result := CutReport{q, []CutDetail{}}
	inside := make([]bool, len(t.labels))
	tree, live := make([]int, 0, g.nodes), make([]int, 0, g.nodes)
	for v, edge := range g.parent {
		if v == t.root || !g.reached[v] {
			continue
		}
		lost, other := g.loss(edge, inside, tree, live)
		if len(lost) == 0 || other+1 < minSteps {
			continue
		}
		names := make([]string, len(lost))
		for j, id := range lost {
			names[j] = t.labels[id]
		}
		slices.Sort(names)
		r := t.rows[edge]
		result.Cuts = append(result.Cuts, CutDetail{r.id, r.fields[2], r.fields[3], r.to, r.age(), other + 1, names})
	}
	cuts := result.Cuts
	sort.Slice(cuts, func(i, j int) bool {
		a, b := cuts[i], cuts[j]
		if a.LostSteps != b.LostSteps {
			return a.LostSteps > b.LostSteps
		}
		if a.Seg != b.Seg {
			return a.Seg > b.Seg
		}
		return a.Key.Key > b.Key.Key
	})
	return result, nil
}

type Head struct {
	Key
	Target    string
	Mya       *float64
	GainSteps int
}

type Frontier struct {
	Query
	Total  int
	Heads  []Head
	starts []start
}

// Frontier counts a step once per head, even through cycles or joins.
// A reached node and all its descendants contribute nothing new.
func (t *Table) Frontier(mode string, top int) (Frontier, error) {
	if top < 0 {
		return Frontier{}, errors.New("入口数不能为负")
	}
	g, q, err := t.selectGraph(mode)
	if err != nil {
		return Frontier{}, err
	}
	f := Frontier{Query: q, Heads: []Head{}}
	seen := slices.Clone(g.reached)
	queue := make([]int, 0, len(seen))
	for v, out := range g.out {
		if g.reached[v] || len(out) == 0 || len(g.in[v]) != 0 {
			continue
		}
		h := Head{Key: t.rows[out[0]].id, Target: t.labels[v]}
		for _, i := range out {
			if h.Mya = t.rows[i].age(); h.Mya != nil {
				break
			}
		}
		queue = append(queue[:0], v)
		seen[v] = true
		for i := 0; i < len(queue); i++ {
			for _, edge := range g.out[queue[i]] {
				h.GainSteps++
				w := t.rows[edge].v
				if !seen[w] {
					seen[w] = true
					queue = append(queue, w)
				}
			}
		}
		for _, w := range queue {
			seen[w] = false
		}
		f.Heads = append(f.Heads, h)
	}
	sort.Slice(f.Heads, func(i, j int) bool {
		a, b := f.Heads[i], f.Heads[j]
		if a.GainSteps != b.GainSteps {
			return a.GainSteps > b.GainSteps
		}
		return a.Target < b.Target
	})
	f.Total = len(f.Heads)
	if top > 0 && top < f.Total {
		f.Heads = f.Heads[:top]
	}
	if len(f.Heads) > 0 {
		f.starts = g.poolStarts()
	}
	return f, nil
}

type start struct {
	age  *float64
	line string
}

// Python's float rendering uses scientific notation outside [1e-4,1e16).
func ageText(age *float64) string {
	if age == nil {
		return "None"
	}
	a := math.Abs(*age)
	if a >= 1e16 || (a != 0 && a < 1e-4) {
		return strconv.FormatFloat(*age, 'e', -1, 64)
	}
	s := strconv.FormatFloat(*age, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// Match gaps-unreach7: first occurrence fixes tie order, last occurrence
// supplies the age and segment of each reachable destination.
func (g *graph) poolStarts() []start {
	var edges []int
	for v, out := range g.out {
		if g.reached[v] {
			edges = append(edges, out...)
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		a, b := g.rows[edges[i]].id, g.rows[edges[j]].id
		if a.Seg != b.Seg {
			return a.Seg < b.Seg
		}
		return a.Key < b.Key
	})
	var pool []start
	index := make(map[int]int)
	for _, edge := range edges {
		r := g.rows[edge]
		i, ok := index[r.v]
		if !ok {
			i = len(pool)
			index[r.v] = i
			pool = append(pool, start{})
		}
		age := r.age()
		pool[i] = start{age, ageText(age) + "\t" + r.id.Seg + "\t" + r.to + "\n"}
	}
	sort.SliceStable(pool, func(i, j int) bool {
		a, b := pool[i].age, pool[j].age
		return a != nil && (b == nil || *a > *b)
	})
	return pool
}

// Pool returns one headerless TSV. Strict time requires two known dates.
// The legacy script retains unknown dates and allows a dating tolerance.
func (f Frontier) Pool(h Head, strict bool) ([]byte, int) {
	var buf bytes.Buffer
	n := 0
	for _, s := range f.starts {
		if strict {
			if h.Mya == nil || s.age == nil || *s.age < *h.Mya {
				continue
			}
		} else if h.Mya != nil && s.age != nil && *s.age < *h.Mya*0.98-0.0001 {
			continue
		}
		buf.WriteString(s.line)
		n++
	}
	return buf.Bytes(), n
}
