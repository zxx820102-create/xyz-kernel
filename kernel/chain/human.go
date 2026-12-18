package chain

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"unicode/utf8"
)

// Match the raw to field, including editorial notes, exactly as cube.py does.
var human = regexp.MustCompile("人类|智人|人体|大脑|情绪|心理|意识|记忆|爱|眼泪|安慰")

type HumanCounts struct {
	HumanSteps, Reached, ViaPending int
}

// Count is the number of distinct human steps that encounter this head.
// The flags always describe its terminal in the canonical graph.
type HumanBreak struct {
	Key
	Count                    int
	ReachableInB, ViaPending bool
}

type HumanReport struct {
	Algorithm, SrcSHA string
	Canonical         struct {
		Mode string
		HumanCounts
		Unreachable []Key
		Breaks      []HumanBreak
		AllIncluded HumanCounts
	}
	LegacyLinks struct {
		LinksSHA              string
		HumanSteps, ReachedZ0 int
		Breaks                []HumanBreak
	}
}

func (c *HumanCounts) add(reached, pending bool) {
	c.HumanSteps++
	if reached {
		c.Reached++
	}
	if pending {
		c.ViaPending++
	}
}

// HumanReach compares the same cube.py cohort on both graphs. The canonical
// graph keeps all included edges, even when an edge is outside that cohort.
func (t *Table) HumanReach(links []byte) (HumanReport, error) {
	var out HumanReport
	// The historical dictionary used a bare key, keeping the last exact 收.
	byKey := make(map[string]int)
	for i, r := range t.rows {
		if r.fields[14] == "收" {
			byKey[r.id.Key] = i
		}
	}
	up, err := linkParents(links, byKey)
	if err != nil {
		return out, err
	}
	b, a := t.graph(false), t.graph(true)
	out.Algorithm, out.SrcSHA = Algorithm, t.srcSHA
	c, l := &out.Canonical, &out.LegacyLinks
	c.Mode, c.Unreachable, l.LinksSHA = "B", []Key{}, digest(links)
	heads, oldHeads := map[int]int{}, map[int]int{}
	for i, r := range t.rows {
		if !r.included || !human.MatchString(r.fields[3]) {
			continue
		}
		hit := b.reached[r.v]
		pending := hit && !a.reached[r.v]
		c.AllIncluded.add(hit, pending)
		if j, ok := byKey[r.id.Key]; !ok || j != i {
			continue
		}
		c.add(hit, pending)
		if !hit {
			c.Unreachable = append(c.Unreachable, r.id)
			b.humanHeads(r.v, heads)
		}
		l.HumanSteps++
		if t.reachesZ0(i, up, oldHeads) {
			l.ReachedZ0++
		}
	}
	c.Breaks, l.Breaks = b.humanBreaks(heads, a), b.humanBreaks(oldHeads, a)
	return out, nil
}

// Reverse from the terminal, just as path resolves a step key. Traverse a
// merged node once per human step, even with parallel edges or cycles.
func (g *graph) humanHeads(v int, counts map[int]int) {
	seen := map[int]bool{v: true}
	q := []int{v}
	for i := 0; i < len(q); i++ {
		for _, edge := range g.in[q[i]] {
			u := g.rows[edge].u
			if len(g.in[u]) == 0 {
				counts[edge]++
			} else if !seen[u] {
				seen[u] = true
				q = append(q, u)
			}
		}
	}
}

// LINKS traverses step keys, not endpoint labels. A path to any Z0 step
// suffices. Only failed searches contribute heads, never a closed cycle.
func (t *Table) reachesZ0(start int, up map[int][]int, counts map[int]int) bool {
	seen := map[int]bool{start: true}
	q := []int{start}
	for i := 0; i < len(q); i++ {
		if t.rows[q[i]].id.Seg == "Z0" {
			return true
		}
		for _, p := range up[q[i]] {
			if !seen[p] {
				seen[p] = true
				q = append(q, p)
			}
		}
	}
	for _, step := range q {
		if len(up[step]) == 0 {
			counts[step]++
		}
	}
	return false
}

func (g *graph) humanBreaks(counts map[int]int, a *graph) []HumanBreak {
	out := make([]HumanBreak, 0, len(counts))
	for i, n := range counts {
		r := g.rows[i]
		hit := g.reached[r.v]
		out = append(out, HumanBreak{r.id, n, hit, hit && !a.reached[r.v]})
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.Count != y.Count {
			return x.Count > y.Count
		}
		if x.Seg != y.Seg {
			return x.Seg < y.Seg
		}
		return x.Key.Key < y.Key.Key
	})
	return out
}

func linkParents(raw []byte, keys map[string]int) (map[int][]int, error) {
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("LINKS: 要求 UTF-8")
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = '\t'
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("LINKS 表头: %w", err)
	}
	p, c := slices.Index(header, "上条 key"), slices.Index(header, "下条 key")
	if p < 0 || c < 0 || slices.Contains(header[p+1:], "上条 key") || slices.Contains(header[c+1:], "下条 key") {
		return nil, fmt.Errorf("LINKS 表头要求唯一的上条 key 和下条 key")
	}
	up := make(map[int][]int)
	for {
		record, err := r.Read()
		if err == io.EOF {
			return up, nil
		}
		if err != nil {
			return nil, fmt.Errorf("LINKS: %w", err)
		}
		if trim(record[p]) == "" || trim(record[c]) == "" {
			line, _ := r.FieldPos(0)
			return nil, fmt.Errorf("LINKS 行 %d: 空 key", line)
		}
		parent, okP := keys[record[p]]
		child, okC := keys[record[c]]
		if okP && okC {
			up[child] = append(up[child], parent)
		}
	}
}
