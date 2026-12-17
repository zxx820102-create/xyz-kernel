package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// simPopCols is the exact header of sim/population.tsv (one row per category).
var simPopCols = []string{"dimension", "category", "unit", "low", "high", "kind", "sample_pct", "scope", "source_org", "source_year", "note"}

// simRow is one population category with its published share range.
type simRow struct {
	Dim, Cat, Kind, Org, Year string
	Low, High, SamplePct      float64
	Scope                     []string // regions this row is limited to; nil = anywhere
}

// Mid is the range midpoint used as the sampling weight.
func (r simRow) Mid() float64 { return (r.Low + r.High) / 2 }

// inScope reports whether the row may apply to a person living in region.
func (r simRow) inScope(region string) bool {
	if len(r.Scope) == 0 {
		return true
	}
	for _, s := range r.Scope {
		if s == region {
			return true
		}
	}
	return false
}

// simPop is the parsed population table, grouped by dimension in file order.
type simPop struct {
	ByDim      map[string][]simRow
	WorldTotal float64 // people, midpoint of the world row
}

// loadSimPop reads and validates <root>/sim/population.tsv.
func loadSimPop(root string) (*simPop, error) {
	path := filepath.Join(root, "sim", "population.tsv")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read sim/population.tsv under %q: %v (run from the repo root or pass --root)", root, err)
	}
	// A Windows checkout may turn LF into CRLF; the table is line-oriented, so normalise first.
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if strings.Join(simPopCols, "\t") != lines[0] {
		return nil, fmt.Errorf("sim/population.tsv: header must be exactly %s", strings.Join(simPopCols, "\t"))
	}
	pop := &simPop{ByDim: map[string][]simRow{}}
	for i, ln := range lines[1:] {
		row, err := parseSimRow(ln)
		if err != nil {
			return nil, fmt.Errorf("sim/population.tsv line %d: %v", i+2, err)
		}
		if row.Dim == "world" {
			pop.WorldTotal = row.Mid() * 1e9
			continue
		}
		pop.ByDim[row.Dim] = append(pop.ByDim[row.Dim], row)
	}
	return pop, pop.check()
}

func parseSimRow(ln string) (simRow, error) {
	f := strings.Split(ln, "\t")
	if len(f) != len(simPopCols) {
		return simRow{}, fmt.Errorf("want %d columns, got %d", len(simPopCols), len(f))
	}
	low, e1 := strconv.ParseFloat(f[3], 64)
	high, e2 := strconv.ParseFloat(f[4], 64)
	if e1 != nil || e2 != nil || low < 0 || high < low {
		return simRow{}, fmt.Errorf("low/high must be numbers with 0<=low<=high")
	}
	if f[5] != "估" && f[5] != "报" && f[5] != "设定" {
		return simRow{}, fmt.Errorf("kind must be 估, 报 or 设定, got %q", f[5])
	}
	if f[5] != "估" && f[5] != "设定" && low != high {
		return simRow{}, fmt.Errorf("a range must be marked 估 (or 设定), not 报")
	}
	if f[8] == "" || f[9] == "" {
		return simRow{}, fmt.Errorf("source_org and source_year are required")
	}
	sp := 0.0
	if f[6] != "" {
		v, err := strconv.ParseFloat(f[6], 64)
		if err != nil || v < 0 {
			return simRow{}, fmt.Errorf("bad sample_pct %q", f[6])
		}
		sp = v
	}
	row := simRow{Dim: f[0], Cat: f[1], Kind: f[5], Org: f[8], Year: f[9], Low: low, High: high, SamplePct: sp}
	if f[7] != "*" && f[7] != "" {
		row.Scope = strings.Split(f[7], ",")
	}
	return row, nil
}

// simRequiredDims are the seven dimensions the sampler needs.
var simRequiredDims = []string{"age_band", "region", "mother_tongue", "literacy", "device_network", "body_cognition", "relation"}

func (p *simPop) check() error {
	for _, d := range simRequiredDims {
		if len(p.ByDim[d]) == 0 {
			return fmt.Errorf("sim/population.tsv: dimension %q has no rows", d)
		}
	}
	if p.WorldTotal <= 0 {
		return fmt.Errorf("sim/population.tsv: missing world total row")
	}
	for _, r := range p.ByDim["relation"] {
		if r.SamplePct <= 0 {
			return fmt.Errorf("relation %q needs sample_pct > 0", r.Cat)
		}
	}
	return nil
}
