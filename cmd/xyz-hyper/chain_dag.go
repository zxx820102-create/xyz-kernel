package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

// chainDAGReport is what `chain dag` prints.
//
// Verdict numbers are counted over ALL included rows, independent of placement, so they match the
// "非作者判 column filled / blank" reading of chain check: VerdictFilled + Unverified == Rows.
// PlacedVerified is the narrower "placed in the DAG and its verdict went through VerifyNode".
// The verifier identity handed to VerifyNode is built from the row id, so it cannot be the author;
// "filled" therefore means "the 非作者判 cell is non-empty", not an independent re-check.
//
// Placement uses AND semantics (a row is placed only after EVERY row ending at its from is placed),
// which is stricter than chain reach (OR: reachable if any row ending at its from is reachable).
// So Placed is not comparable with chain reach counts. Breaks are rows with no parent at all;
// Blocked are rows never placed because an upstream break or cycle blocks them (not breaks).
type chainDAGReport struct {
	DAG            string   `json:"dag"` // "ok" only when every included row was placed
	Rows           int      `json:"rows"`
	Placed         int      `json:"placed"`
	Breaks         int      `json:"breaks"`
	Blocked        int      `json:"blocked"`
	Rejected       int      `json:"rejected"`
	VerdictFilled  int      `json:"verdict_filled"`
	Unverified     int      `json:"unverified"` // rows whose 非作者判 cell is blank, placed or not
	PlacedVerified int      `json:"placed_verified"`
	Semantics      string   `json:"semantics"`
	BreakKeys      []string `json:"break_keys"`
}

const chainDAGSemantics = "placed 用「与」语义（所有父先入链），与 chain reach 的「或」口径不同；blocked 是卡在上游环或断之后，不是断点；unverified 只数非作者判为空的收录行"

type dagRow struct {
	seg, key, from, to, scale, mya, verdict, evidence string
	fromID, toID                                      string
}

func blankChainField(s string) bool {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }) == ""
}

// dagRows reads the included rows (with normalized endpoint ids) from the table's own projection,
// so endpoint matching uses exactly the same normalization as chain reach/check.
func dagRows(t *chain.Table) []dagRow {
	edges, _ := t.Tables()
	lines := strings.Split(strings.TrimSuffix(string(edges), "\n"), "\n")
	var rows []dagRow
	for _, l := range lines[1:] {
		c := strings.Split(l, "\t")
		if len(c) != 18 {
			continue
		}
		rows = append(rows, dagRow{seg: c[0], key: c[1], from: c[2], to: c[3], mya: c[6], scale: c[7],
			verdict: c[12], evidence: c[15], fromID: c[16], toID: c[17]})
	}
	return rows
}

func resolveDAGParents(i int, fromID string, byTo map[string][]int, state []int, hash []string) (ps []string, nParents int, ready bool) {
	cands := byTo[fromID]
	for _, p := range cands {
		if p != i {
			nParents++
		}
	}
	if nParents == 0 {
		return nil, 0, true
	}
	ps = make([]string, 0, nParents)
	for _, p := range cands {
		if p == i {
			continue
		}
		if state[p] != 1 {
			return nil, nParents, false
		}
		ps = append(ps, hash[p])
	}
	return ps, nParents, true
}

func runChainDAGPropagation(rows []dagRow, byTo map[string][]int, rootFrom string, state []int, hash []string, add func(int, []string) bool) {
	for progress := true; progress; {
		progress = false
		for i, r := range rows {
			if state[i] != 0 {
				continue
			}
			ps, nParents, ready := resolveDAGParents(i, r.fromID, byTo, state, hash)
			if nParents == 0 {
				if r.fromID == rootFrom {
					progress = add(i, nil) || progress
				} else {
					add(i, []string{"endpoint:" + r.fromID})
					progress = true
				}
				continue
			}
			if ready {
				progress = add(i, ps) || progress
			}
		}
	}
}

func placeChainDAGRow(dag *core.CosmicCommonsDAG, r dagRow, parents []string, rep *chainDAGReport) (string, int) {
	epoch, _ := strconv.ParseFloat(strings.TrimSpace(r.mya), 64)
	nd, err := dag.AddNode(epoch*1e6, r.scale, r.seg+"/"+r.key+" "+r.from+"→"+r.to, r.evidence, "作者:"+r.seg, parents)
	if err != nil {
		if strings.Contains(err.Error(), "ERR_COSMIC_MISSING_CAUSAL_PARENT") {
			rep.Breaks++
			rep.BreakKeys = append(rep.BreakKeys, r.seg+"/"+r.key)
			return "", 2
		}
		rep.Rejected++
		return "", 3
	}
	rep.Placed++
	if !blankChainField(r.verdict) {
		if _, err := dag.VerifyNode(nd.NodeHash, "非作者判:"+r.seg+"/"+r.key); err == nil {
			rep.PlacedVerified++
		}
	}
	return nd.NodeHash, 1
}

// buildChainDAG turns the included from->to rows of a chain table into CosmicCommonsDAG nodes
// (one node per row; its parents are the rows that end where this row starts). A row whose
// parent does not exist is a break (AddNode refuses it). Placed rows that carry a non-author
// verdict are passed to VerifyNode under a verifier identity distinct from the author. Unverified
// counts blank verdict cells over all included rows, whether placed or not.
func buildChainDAG(t *chain.Table) chainDAGReport {
	rows := dagRows(t)
	rep := chainDAGReport{Rows: len(rows), BreakKeys: []string{}, Semantics: chainDAGSemantics}
	for _, r := range rows {
		if !blankChainField(r.verdict) {
			rep.VerdictFilled++
		}
	}
	rep.Unverified = rep.Rows - rep.VerdictFilled
	dag := core.NewCosmicCommonsDAG()
	byTo := map[string][]int{}
	rootFrom := ""
	for i, r := range rows {
		byTo[r.toID] = append(byTo[r.toID], i)
		if r.seg == "Z0" && r.key == "Z0-1" {
			rootFrom = r.fromID
		}
	}
	hash := make([]string, len(rows))
	state := make([]int, len(rows)) // 0 waiting, 1 placed, 2 break, 3 rejected
	add := func(i int, parents []string) bool {
		h, st := placeChainDAGRow(dag, rows[i], parents, &rep)
		hash[i], state[i] = h, st
		return st == 1
	}
	runChainDAGPropagation(rows, byTo, rootFrom, state, hash, add)
	for i := range rows {
		if state[i] == 0 {
			rep.Blocked++
		}
	}
	rep.DAG = "ok"
	if rep.Placed != rep.Rows {
		rep.DAG = "broken"
	}
	return rep
}

func runChainDAG(t *chain.Table, enc interface{ Encode(any) error }) error {
	rep := buildChainDAG(t)
	if rep.Rows == 0 {
		return fmt.Errorf("链表没有收录行")
	}
	return enc.Encode(rep)
}
