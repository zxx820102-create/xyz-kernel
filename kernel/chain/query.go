package chain

import (
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"
)

//go:embed how.tsv
var howTable string

//go:embed rel.tsv
var relTable string

const relationAnalogy = "启发类比"

var allowedRelations = map[string]bool{
	"物理因果":          true,
	"调节":            true,
	"历史继承":          true,
	"数学推导":          true,
	"证据支持":          true,
	relationAnalogy: true,
}

func parseRelTable(raw string) map[Key]string {
	m := map[Key]string{}
	seen := map[Key]bool{}
	for _, line := range strings.Split(strings.TrimPrefix(raw, "seg\tkey\t关系\t依据\n"), "\n") {
		if line == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			continue
		}
		k := Key{cols[0], cols[1]}
		if seen[k] {
			delete(m, k)
			continue
		}
		seen[k] = true
		if cols[2] == "未知" || allowedRelations[cols[2]] {
			m[k] = cols[2]
		}
	}
	return m
}

var relByKey = parseRelTable(relTable)

func relation(id Key, how string) string {
	if cat, ok := relByKey[id]; ok {
		return cat
	}
	result := ""
	for _, line := range strings.Split(strings.TrimPrefix(howTable, "how\tcategory\n"), "\n") {
		text, category, ok := strings.Cut(line, "\t")
		if ok && text == how {
			if result != "" {
				return "未知"
			}
			result = category
		}
	}
	if result == "" {
		return "未知"
	}
	return result
}

type Node struct {
	ID, Label string
	Component *int
}

func (g *graph) node(v int) Node {
	label := g.labels[v]
	n := Node{ID: digest([]byte(label)), Label: label}
	if c := g.component[v]; c != 0 {
		n.Component = &c
	}
	return n
}

type Query struct {
	Algorithm, SrcSHA, Mode string
	Root                    Node
}

func (t *Table) selectGraph(mode string) (*graph, Query, error) {
	if mode != "A" && mode != "B" {
		return nil, Query{}, errors.New("须显式指定 --mode A 或 --mode B")
	}
	g := t.graph(mode == "A")
	return g, Query{Algorithm, t.srcSHA, mode, g.node(t.root)}, nil
}

type Gap struct {
	Key
	Component int
}
type Gaps struct {
	Query
	Heads, Tails []Node
	Unreachable  []Gap
}

func (t *Table) Gaps(mode string) (Gaps, error) {
	g, q, err := t.selectGraph(mode)
	if err != nil {
		return Gaps{}, err
	}
	gaps := Gaps{q, []Node{}, []Node{}, []Gap{}}
	for i, c := range g.component {
		if c == 0 {
			continue
		}
		if len(g.in[i]) == 0 {
			gaps.Heads = append(gaps.Heads, g.node(i))
		}
		if len(g.out[i]) == 0 {
			gaps.Tails = append(gaps.Tails, g.node(i))
		}
	}
	for _, r := range t.rows {
		if r.included && !(mode == "A" && (r.pending || r.analogy)) && !g.reached[r.u] {
			gaps.Unreachable = append(gaps.Unreachable, Gap{r.id, g.component[r.u]})
		}
	}
	return gaps, nil
}

// Match across the entire node table before applying A or B. A step key
// is an additional TT-08 shorthand for its terminal node.
func (t *Table) target(s string) (int, error) {
	if s == "" {
		return 0, errors.New("空目标")
	}
	hits := map[int]bool{}
	for i, label := range t.labels {
		if s == label || strings.HasPrefix(digest([]byte(label)), strings.ToLower(s)) {
			hits[i] = true
		}
	}
	if len(hits) == 0 {
		for _, r := range t.rows {
			if r.included && (s == r.id.Key || s == r.id.Seg+"/"+r.id.Key) {
				hits[r.v] = true
			}
		}
	}
	if len(hits) > 1 {
		return 0, fmt.Errorf("目标有歧义，匹配 %d 个节点", len(hits))
	}
	for v := range hits {
		return v, nil
	}
	return 0, errors.New("未知目标")
}

type Step struct {
	Key
	From, To, Layer, Grade, Verdict, How, Relation, Page, Revision, Quote string
}
type WeakStep struct {
	Number int
	Reason string
}
type Path struct {
	Query
	Target     Node
	Status     string
	ViaPending bool
	Steps      []Step
	Weakest    []WeakStep
}

func (r row) strength() (int, string) {
	if r.pending {
		return 0, "待核"
	}
	if strings.HasPrefix(trim(r.fields[12]), "半撑") {
		return 0, "半撑"
	}
	grade, _, _ := strings.Cut(strings.Map(width, r.fields[10]), "(")
	switch trim(grade) {
	case "断点":
		return 0, "断点"
	case "假说", "预测":
		return 1, trim(grade)
	case "我们推断":
		return 2, "我们推断"
	case "原句直说":
		return 3, "原句直说"
	}
	return 0, "未知等级"
}

func (t *Table) Path(mode, target string) (Path, error) {
	g, q, err := t.selectGraph(mode)
	if err != nil {
		return Path{}, err
	}
	v, err := t.target(target)
	if err != nil {
		return Path{}, err
	}
	p := Path{Query: q, Target: g.node(v), Status: "无步骤", Steps: []Step{}, Weakest: []WeakStep{}}
	if !g.reached[v] {
		p.Status = "不可达"
		return p, nil
	}
	var path []int
	for v != t.root {
		e := g.parent[v]
		path = append(path, e)
		v = t.rows[e].u
	}
	slices.Reverse(path)
	weakest := 4
	for i, e := range path {
		r := t.rows[e]
		f := r.fields
		layer := "常规"
		if r.pending {
			p.ViaPending = true
			layer = "待核"
		}
		p.Status = "可达"
		p.Steps = append(p.Steps, Step{r.id, r.from, r.to, layer, f[10], f[12], f[5], relation(r.id, f[5]), f[8], f[9], f[15]})
		rank, reason := r.strength()
		if rank < weakest {
			p.Weakest = p.Weakest[:0]
			weakest = rank
		}
		if rank == weakest {
			p.Weakest = append(p.Weakest, WeakStep{i + 1, reason})
		}
	}
	return p, nil
}
