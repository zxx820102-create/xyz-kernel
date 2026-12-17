package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const simTestRoot = "../.."

// simLeakTokens are assembled at runtime so this file never trips the repo leak gate itself.
func simLeakTokens() []string {
	return []string{"/" + "Users" + "/", "/" + "Volumes" + "/", "PRIVATE " + "KEY"}
}

func simRun(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errw bytes.Buffer
	code := runSim(args, simTestRoot, &out, &errw)
	return out.String(), errw.String(), code
}

func simOpenTasks() map[string]bool {
	open := map[string]bool{}
	for _, tk := range loadOpenTasks(simTestRoot + "/TASKS.json") {
		open[tk.ID] = true
	}
	return open
}

func TestSimPopulationTableWellFormed(t *testing.T) {
	pop, err := loadSimPop(simTestRoot)
	if err != nil {
		t.Fatal(err)
	}
	if pop.WorldTotal < 8e9 || pop.WorldTotal > 8.6e9 {
		t.Fatalf("world total %v out of plausible range", pop.WorldTotal)
	}
	for _, d := range simRequiredDims {
		sum := 0.0
		for _, r := range pop.ByDim[d] {
			sum += r.Mid()
			if r.Org == "" || r.Year == "" {
				t.Fatalf("%s/%s lacks source", d, r.Cat)
			}
		}
		if d == "mother_tongue" || d == "relation" {
			continue // scoped / design rows are not a plain partition
		}
		if sum < 90 || sum > 110 {
			t.Fatalf("dimension %s midpoints sum to %.1f, want about 100", d, sum)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(simTestRoot, "sim", "population.tsv"))
	for _, tok := range simLeakTokens() {
		if strings.Contains(string(raw), tok) {
			t.Fatalf("population.tsv contains %q", tok)
		}
	}
}

func TestSimPopulationRejectsBadRows(t *testing.T) {
	bad := []string{
		"age_band\tA\tpct\t5\t3\t估\t\t*\torg\t2024\tn",
		"age_band\tA\tpct\t3\t5\t报\t\t*\torg\t2024\tn",
		"age_band\tA\tpct\t3\t5\t估\t\t*\t\t2024\tn",
		"age_band\tA\tpct\t3\t5\t猜\t\t*\torg\t2024\tn",
		"age_band\tA\tpct\t3\t5\t估\t\t*\torg\t2024",
		"age_band\tA\tpct\tx\t5\t估\t\t*\torg\t2024\tn",
		"relation\tR\tpct\t3\t5\t设定\t-1\t*\torg\t2024\tn",
	}
	for _, ln := range bad {
		if _, err := parseSimRow(ln); err == nil {
			t.Errorf("row accepted but should fail: %q", ln)
		}
	}
}

func TestSimSampleSameSeedSameBytes(t *testing.T) {
	for _, extra := range [][]string{{}, {"--json"}} {
		args := append([]string{"sample", "--seed", "7", "--n", "12"}, extra...)
		a, _, c1 := simRun(t, args...)
		b, _, c2 := simRun(t, args...)
		if c1 != 0 || c2 != 0 || a == "" || a != b {
			t.Fatalf("same seed must give identical bytes (codes %d,%d, len %d)", c1, c2, len(a))
		}
		other, _, _ := simRun(t, append([]string{"sample", "--seed", "8", "--n", "12"}, extra...)...)
		if other == a {
			t.Fatalf("different seed gave identical output")
		}
	}
}

func TestSimSampleRulesHoldAcrossManySeeds(t *testing.T) {
	pop, err := loadSimPop(simTestRoot)
	if err != nil {
		t.Fatal(err)
	}
	open := simOpenTasks()
	banned := []string{"治病", "治疗", "治愈", "根治", "痊愈", "疗效", "康复", "缺爱"}
	roles := map[string]bool{}
	for seed := int64(1); seed <= 300; seed++ {
		people, err := SampleWave(simTestRoot, pop, seed, 24)
		if err != nil {
			t.Fatal(err)
		}
		sum := 0.0
		for _, p := range people {
			roles[p.Role] = true
			sum += p.Weight
			checkSimPerson(t, p, open, banned)
		}
		if sum < 0.999 || sum > 1.001 {
			t.Fatalf("seed %d weights sum to %v", seed, sum)
		}
	}
	if len(roles) != len(simRules) {
		t.Fatalf("only %d of %d roles ever drawn", len(roles), len(simRules))
	}
}

func checkSimPerson(t *testing.T, p simPerson, open map[string]bool, banned []string) {
	t.Helper()
	minor := p.AgeBand == simAge014 || p.AgeBand == simAge1517
	if minor != (p.Role == roleChild) {
		t.Fatalf("%s: minors exist only as the child role: %+v", p.ID, p)
	}
	if p.Role == roleChild && p.Companion == "" {
		t.Fatalf("%s: child without an adult beside them", p.ID)
	}
	if p.Goal == "" || p.GoalRef == "" || p.Allowed == "" || p.Weight <= 0 || p.Represents <= 0 {
		t.Fatalf("%s: incomplete card %+v", p.ID, p)
	}
	for _, w := range banned {
		if strings.Contains(p.Goal, w) || strings.Contains(strings.Join(p.Notes, ""), w) {
			t.Fatalf("%s (%s): forbidden claim %q in goal %q", p.ID, p.Role, w, p.Goal)
		}
	}
	if id := strings.TrimPrefix(p.GoalRef, "TASKS.json#"); id != p.GoalRef && !open[id] {
		t.Fatalf("%s: goal cites task %q that is not open", p.ID, id)
	}
	if p.CanReadSource {
		if p.Device == simDevOff || p.Device == simDevPhone {
			t.Fatalf("%s: coder without a computer", p.ID)
		}
		return
	}
	for _, w := range []string{"kernel/", ".go", "源码"} {
		if strings.Contains(p.Goal, w) {
			t.Fatalf("%s: non-coder goal mentions source (%q): %s", p.ID, w, p.Goal)
		}
	}
	if !strings.Contains(p.Allowed, "不许读") {
		t.Fatalf("%s: non-coder lacks the no-source rule", p.ID)
	}
	if (p.Role == roleDoctor || p.Role == roleTeacher || p.Role == roleDesigner) && p.Literacy != simLitFluent {
		t.Fatalf("%s: professional who cannot read fluently", p.ID)
	}
}

func TestSimCoderGoalsCiteOpenTasks(t *testing.T) {
	pop, err := loadSimPop(simTestRoot)
	if err != nil {
		t.Fatal(err)
	}
	open := simOpenTasks()
	seen := 0
	for seed := int64(1); seed <= 100; seed++ {
		people, err := SampleWave(simTestRoot, pop, seed, 24)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range people {
			if p.Role != roleNewcoder && p.Role != roleMaintainer {
				continue
			}
			seen++
			id := strings.TrimPrefix(p.GoalRef, "TASKS.json#")
			if !open[id] || !strings.Contains(p.Goal, id) {
				t.Fatalf("%s: coder goal %q does not match an open task (%q)", p.ID, p.Goal, p.GoalRef)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no coder drawn in 100 waves")
	}
}

func TestSimCLIErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"nope"},
		{"sample", "--n", "0"},
		{"sample", "--n", "10001"},
		{"sample", "--bogus"},
		{"sample", "--seed", "abc"},
	}
	for _, c := range cases {
		out, _, code := simRun(t, c...)
		if code != 2 || out != "" {
			t.Errorf("args %v: want exit 2 and no stdout, got %d %q", c, code, out)
		}
	}
	var out, errw bytes.Buffer
	if code := runSim([]string{"sample", "--root", t.TempDir()}, ".", &out, &errw); code != 1 || !strings.Contains(errw.String(), "repo root") {
		t.Errorf("missing sim/ should exit 1 with a hint, got %d %q", code, errw.String())
	}
}

func TestSimDefaultsAndTextCard(t *testing.T) {
	out, _, code := simRun(t, "sample")
	if code != 0 || strings.Count(out, "\n[S1-") != 12 {
		t.Fatalf("default should be seed 1, 12 people; got code %d:\n%s", code, out)
	}
	for _, want := range []string{"模拟", "权重", "目标：", "依据："} {
		if !strings.Contains(out, want) {
			t.Fatalf("text card lacks %q", want)
		}
	}
	js, _, _ := simRun(t, "sample", "--n", "3", "--json")
	if !strings.Contains(js, `"people"`) || !strings.Contains(js, `"note": "模拟`) {
		t.Fatalf("json output malformed: %s", js)
	}
}

func TestSimFrictionLedgerFormat(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(simTestRoot, "sim", "FRICTION.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows checkouts may hand us CRLF; the ledger is line-oriented, so normalise first.
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	want := "id\tfound_at\tfound_by\trole\tgoal\tstep_blocked\trepro_cmd\tobserved\texpected\tseverity\tstatus\tcandidate_card"
	if lines[0] != want {
		t.Fatalf("FRICTION.tsv header changed:\n%s", lines[0])
	}
	ids := map[string]bool{}
	for i, ln := range lines[1:] {
		f := strings.Split(ln, "\t")
		if len(f) != 12 {
			t.Fatalf("line %d: %d columns", i+2, len(f))
		}
		for j, c := range f {
			if strings.TrimSpace(c) == "" {
				t.Fatalf("line %d column %d empty (every field, especially repro_cmd, is required)", i+2, j+1)
			}
		}
		if ids[f[0]] {
			t.Fatalf("duplicate id %s", f[0])
		}
		ids[f[0]] = true
		for _, tok := range simLeakTokens() {
			if strings.Contains(ln, tok) {
				t.Fatalf("line %d contains %q", i+2, tok)
			}
		}
	}
}
