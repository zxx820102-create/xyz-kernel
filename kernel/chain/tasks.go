package chain

import (
	"sort"
)

// A node touched by this many different seg values is a generic name
// (幸存者、证据、生命): replacing it by nearby words proves nothing.
const genericSegs = 3

// DefaultUpstream is how many different-direction upstream steps a repair must bring.
const DefaultUpstream = 3

type NextStep struct {
	Key
	To, Mya string
}

// Task is one repair card for one cut edge. It carries pointers into the
// frozen table only: keys, endpoints, counts and the years of the next steps.
type Task struct {
	Key
	Grade, From, To           string
	LostNodes, LostOtherSteps int
	NextSteps                 []NextStep
	ToSegs                    int
	GenericTo                 bool
	UpstreamNeeded            int
}

type TaskList struct {
	Query
	MinLostOtherSteps, UpstreamNeeded int
	Tasks                             []Task
}

// CutTasks lists every cut edge that loses at least min other steps, largest
// loss first. It reuses the O(E) cut computation of Reach, so the two agree.
func (t *Table) CutTasks(mode string, min int) (TaskList, error) {
	g, q, err := t.selectGraph(mode)
	if err != nil {
		return TaskList{}, err
	}
	list := TaskList{Query: q, MinLostOtherSteps: min, UpstreamNeeded: DefaultUpstream, Tasks: []Task{}}
	inside := make([]bool, len(g.labels))
	tree, live := make([]int, 0, g.nodes), make([]int, 0, g.nodes)
	for i, r := range g.rows {
		if !r.included || (mode == "A" && r.pending) {
			continue
		}
		nodes, steps := g.loss(i, inside, tree, live)
		if len(nodes) == 0 || steps < min {
			continue
		}
		task := Task{Key: r.id, Grade: r.fields[10], From: r.from, To: r.to, LostNodes: len(nodes), LostOtherSteps: steps,
			NextSteps: []NextStep{}, UpstreamNeeded: DefaultUpstream}
		segs := map[string]bool{}
		for _, e := range g.in[r.v] {
			segs[g.rows[e].id.Seg] = true
		}
		for _, e := range g.out[r.v] {
			n := g.rows[e]
			segs[n.id.Seg] = true
			task.NextSteps = append(task.NextSteps, NextStep{n.id, n.to, trim(n.fields[6])})
		}
		task.ToSegs = len(segs)
		task.GenericTo = len(segs) >= genericSegs
		list.Tasks = append(list.Tasks, task)
	}
	sort.SliceStable(list.Tasks, func(i, j int) bool {
		a, b := list.Tasks[i], list.Tasks[j]
		if a.LostOtherSteps != b.LostOtherSteps {
			return a.LostOtherSteps > b.LostOtherSteps
		}
		if a.Seg != b.Seg {
			return a.Seg < b.Seg
		}
		return a.Key.Key < b.Key.Key
	})
	return list, nil
}
