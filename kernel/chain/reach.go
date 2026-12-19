package chain

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var english = regexp.MustCompile(`(?i)w[iİı]sh|prayer`)
var wish = regexp.MustCompile(`许愿|許願|心愿|心願|愿望|願望|祈愿|祈願|发愿|發願|祈求|祈福|祝愿|祝願|掷愿|擲願|愿心|願心|愿力|願力|誓愿|誓願|願い|祷告|禱告|祈祷|祈禱|今天.*[愿願]|当代.*[愿願]|现代.*[愿願]|愿景|願景`)

type Count struct {
	Num, Den int
	Pct      string
}

func (c *Count) add(hit bool) {
	c.Den++
	if hit {
		c.Num++
	}
}
func (c Count) percent() Count {
	c.Pct = "无数据"
	if c.Den != 0 {
		c.Pct = fmt.Sprintf("%.1f%%", 100*float64(c.Num)/float64(c.Den))
	}
	return c
}

type Cut struct {
	Key
	Grade, Status                            string
	Before, After, LostNodes, LostOtherSteps int
}
type Reading struct {
	Count
	WeakComponents     int
	WishReach          Count
	ByGrade, ByVerdict map[string]Count
}
type Layer struct {
	Reading
	Cuts []Cut
}
type Report struct {
	Algorithm, SrcSHA, ProjectionSHA string
	A                                Layer
	B                                struct {
		Regular, Pending Count
		ViaPending       int
		Layer
	}
	Legacy                                                          Reading
	Candidates, BlankVerdict, Overlap, MissingRevision, MissingBoth int
}

type graph struct {
	*Table
	out, in           [][]int
	parent, component []int
	reached           []bool
	nodes, components int
}

func (t *Table) graph(regularOnly bool) *graph {
	n := len(t.labels)
	g := &graph{Table: t, out: make([][]int, n), in: make([][]int, n), parent: make([]int, n), component: make([]int, n), reached: make([]bool, n)}
	for i, r := range t.rows {
		if !r.included || (regularOnly && (r.pending || r.analogy)) {
			continue
		}
		g.out[r.u] = append(g.out[r.u], i)
		g.in[r.v] = append(g.in[r.v], i)
	}
	for _, edges := range g.out {
		if len(edges) < 2 {
			continue
		}
		sort.Slice(edges, func(i, j int) bool {
			a, b := t.rows[edges[i]].id, t.rows[edges[j]].id
			if a.Seg != b.Seg {
				return a.Seg < b.Seg
			}
			return a.Key < b.Key
		})
	}
	q := []int{t.root}
	g.reached[t.root] = true
	for i := 0; i < len(q); i++ {
		for _, e := range g.out[q[i]] {
			v := t.rows[e].v
			if !g.reached[v] {
				g.parent[v] = e
				g.reached[v] = true
				q = append(q, v)
			}
		}
	}
	g.nodes = len(q)
	g.weak()
	return g
}

func (g *graph) weak() {
	q := make([]int, 0, len(g.labels))
	for u := range g.labels {
		if g.component[u] != 0 || len(g.in[u])+len(g.out[u]) == 0 {
			continue
		}
		g.components++
		visit := func(v int) {
			if g.component[v] == 0 {
				g.component[v] = g.components
				q = append(q, v)
			}
		}
		q = q[:0]
		visit(u)
		for i := 0; i < len(q); i++ {
			for _, e := range g.in[q[i]] {
				visit(g.rows[e].u)
			}
			for _, e := range g.out[q[i]] {
				visit(g.rows[e].v)
			}
		}
	}
}

// Only BFS tree edges can disconnect a node. For each such edge, every
// node outside its subtree still has its original tree path. Seed a search
// inside the subtree from every remaining incoming edge from outside it.
// This counts parallel replacements, cycles and downstream reconvergence.
func (g *graph) loss(block int, inside []bool, tree, live []int) (lost []int, steps int) {
	r := g.rows[block]
	if !g.reached[r.u] || r.v == g.root || g.parent[r.v] != block {
		return nil, 0
	}
	tree = append(tree[:0], r.v)
	inside[r.v] = true
	for i := 0; i < len(tree); i++ {
		for _, e := range g.out[tree[i]] {
			v := g.rows[e].v
			if v != g.root && g.parent[v] == e {
				inside[v] = true
				tree = append(tree, v)
			}
		}
	}
	live = live[:0]
	for _, v := range tree {
		for _, e := range g.in[v] {
			u := g.rows[e].u
			if e != block && g.reached[u] && !inside[u] {
				inside[v] = false
				live = append(live, v)
				break
			}
		}
	}
	for i := 0; i < len(live); i++ {
		for _, e := range g.out[live[i]] {
			v := g.rows[e].v
			if inside[v] {
				inside[v] = false
				live = append(live, v)
			}
		}
	}
	// Compact the lost nodes in the caller’s scratch buffer.
	lost = tree[:0]
	for _, v := range tree {
		if inside[v] {
			inside[v] = false
			lost = append(lost, v)
			steps += len(g.out[v])
		}
	}
	return
}

func (g *graph) cuts(before int, regular bool) []Cut {
	inside := make([]bool, len(g.labels))
	tree, live := make([]int, 0, g.nodes), make([]int, 0, g.nodes)
	var cuts []Cut
	reason := "缺边"
	for i, r := range g.rows {
		if !r.included {
			continue
		}
		if regular && (r.pending || r.analogy) {
			if r.id == control {
				reason = "A 排除待核"
			}
			continue
		}
		lost, steps := g.loss(i, inside, tree, live)
		nodes := len(lost)
		if nodes == 0 && r.id != control {
			continue
		}
		c := Cut{r.id, r.fields[10], "割边", before, before - steps, nodes, steps}
		if g.reached[r.u] {
			c.After--
		}
		if nodes == 0 {
			c.Status = "非割边"
		}
		if r.id == control {
			reason = ""
		}
		cuts = append(cuts, c)
	}
	if reason != "" {
		cuts = append(cuts, Cut{Key: control, Status: reason, Before: before, After: before})
	}
	return cuts
}

func group(groups map[string]Count, label string, hit bool) {
	c := groups[label]
	c.add(hit)
	groups[label] = c
}
func (l *Layer) add(r row, hit, terminal, matched bool) {
	l.Count.add(hit)
	if matched {
		l.WishReach.add(terminal)
	}
	group(l.ByGrade, r.fields[10], hit)
	v := r.fields[12]
	if trim(v) == "" {
		v = ""
	}
	group(l.ByVerdict, v, hit)
}
func (g *graph) finish(l *Layer, regular bool) {
	l.Count = l.Count.percent()
	l.WishReach = l.WishReach.percent()
	for _, groups := range []map[string]Count{l.ByGrade, l.ByVerdict} {
		for k, c := range groups {
			groups[k] = c.percent()
		}
	}
	l.WeakComponents = g.components
	l.Cuts = g.cuts(l.Num, regular)
}
func (s *Report) metadata(r row) {
	if r.fields[10] == "候选" {
		s.Candidates++
	}
	if trim(r.fields[12]) == "" {
		s.BlankVerdict++
		if r.fields[10] == "候选" {
			s.Overlap++
		}
	}
	if trim(r.fields[9]) == "" {
		s.MissingRevision++
		if trim(r.fields[8]) == "" {
			s.MissingBoth++
		}
	}
}

// Keep the Python search field-local. Most labels contain neither a wish
// character nor an English search term, so avoid a full regexp scan there.
func matches(s string) bool {
	if strings.Contains(s, "人今天") || strings.Contains(s, "许下") || strings.Contains(s, "許下") {
		return true
	}
	if strings.ContainsAny(s, "愿願祈祷禱") && wish.MatchString(s) {
		return true
	}
	return strings.ContainsAny(s, "wWpP") && english.MatchString(s)
}

// Reach reports both policies and the historical combined reading, without
// selecting either policy for the caller.
func (t *Table) Reach() Report {
	a, b := t.graph(true), t.graph(false)
	s := Report{Algorithm: Algorithm, SrcSHA: t.srcSHA, ProjectionSHA: t.projectionSHA}
	for _, l := range []*Layer{&s.A, &s.B.Layer} {
		l.ByGrade = map[string]Count{}
		l.ByVerdict = map[string]Count{}
	}
	for _, r := range t.rows {
		if !r.included {
			continue
		}
		s.metadata(r)
		m := matches(r.fields[2]) || matches(r.fields[3]) || matches(r.fields[4])
		s.B.add(r, b.reached[r.u], b.reached[r.v], m)
		if r.pending {
			s.B.Pending.add(b.reached[r.u])
			continue
		}
		if r.analogy {
			s.B.Regular.add(b.reached[r.u])
			continue
		}
		s.A.add(r, a.reached[r.u], a.reached[r.v], m)
		s.B.Regular.add(b.reached[r.u])
		if b.reached[r.u] && !a.reached[r.u] {
			s.B.ViaPending++
		}
	}
	a.finish(&s.A, true)
	b.finish(&s.B.Layer, false)
	s.B.Regular = s.B.Regular.percent()
	s.B.Pending = s.B.Pending.percent()
	s.Legacy = s.B.Reading
	return s
}
