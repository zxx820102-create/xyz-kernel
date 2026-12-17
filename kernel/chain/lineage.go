package chain

import (
	"errors"
	"strings"
)

// WishTarget is the fixed wish node of the frozen chain. WishLineage never
// takes a target from a caller.
const WishTarget = "林村许愿树场域"

// lineageForbidden are words a lineage must never carry: it tells where a wish
// came from, not what a wish does. 医学伦理护栏（DECISION-LOG 第 69 行）：不说爱能治病、病是缺爱。
var lineageForbidden = []string{"治愈", "治疗", "治好", "根治", "痊愈", "康复", "改善", "疗效", "疗愈", "缺爱", "癌"}

// LineageForbidden returns a copy of the forbidden words, for tests and callers that must scan.
func LineageForbidden() []string { return append([]string(nil), lineageForbidden...) }

type LineageStep struct {
	Key
	From, To, Page, Revision string
}

// Lineage is the way from the chain root to a wish: keys, endpoints, the
// wiki page and revision, and the numbers of the weakest steps. No quotation
// and no judgement text.
type Lineage struct {
	Algorithm, SrcSHA string
	Root              Key
	Steps             []LineageStep
	WeakestSteps      []int
}

// WishLineage walks the regular (mode A) path to WishTarget. It fails closed:
// an unreachable target or any forbidden word in the output yields an error and no lineage.
func (t *Table) WishLineage() (Lineage, error) {
	p, err := t.Path("A", WishTarget)
	if err != nil {
		return Lineage{}, err
	}
	if p.Status != "可达" || p.ViaPending || len(p.Steps) == 0 {
		return Lineage{}, errors.New("愿节点不可达或经待核步")
	}
	l := Lineage{Algorithm: p.Algorithm, SrcSHA: p.SrcSHA, Root: root, Steps: make([]LineageStep, 0, len(p.Steps)), WeakestSteps: []int{}}
	for _, s := range p.Steps {
		l.Steps = append(l.Steps, LineageStep{s.Key, s.From, s.To, s.Page, s.Revision})
		for _, text := range []string{s.Seg, s.Key.Key, s.From, s.To, s.Page, s.Revision} {
			for _, w := range LineageForbidden() {
				if strings.Contains(text, w) {
					return Lineage{}, errors.New("路径含禁词，不输出")
				}
			}
		}
	}
	for _, w := range p.Weakest {
		l.WeakestSteps = append(l.WeakestSteps, w.Number)
	}
	return l, nil
}
