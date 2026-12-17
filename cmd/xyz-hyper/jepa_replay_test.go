package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const (
	replayPrev = "[0.5,0.5,0.5,0.5,0.5,0.5,0.5,0.5,-0.1,0,0,0,0,0,0,0]"
	replayNext = "[1,1,1,1,1,1,1,1,0,0,0,0,0,0,0,0]"
)

func replayRow(a int) string {
	return fmt.Sprintf(`{"prev":%s,"action":%d,"next":%s}`+"\n", replayPrev, a, replayNext)
}

func TestJEPAReplayScoresRecordedActionsBeforeUpdates(t *testing.T) {
	if buildCommandTable()["jepa-replay"] == nil {
		t.Fatal("CLI route missing")
	}
	var x, y core.OrganSnapshot
	if json.Unmarshal([]byte(replayPrev), &x) != nil || json.Unmarshal([]byte(replayNext), &y) != nil {
		t.Fatal("invalid fixture")
	}
	m := core.NewJEPAWorldModel()
	// The first plan has to hold. The recorded intervention is compact.
	// Only the third prediction can use the first compact transition.
	first := m.ObserveTransition(x, y, core.ActionCompactLiver)
	m.ObserveTransition(x, y, core.ActionHold)
	third := m.ObserveTransition(x, y, core.ActionCompactLiver)
	want := (2*first + third) / (3 * core.JEPALatentDim)
	wantFrozen := first / core.JEPALatentDim
	if !(want < wantFrozen) {
		t.Fatal("fixture must distinguish learning from frozen predictions")
	}
	input := replayRow(1) + replayRow(0) + replayRow(1)
	for _, source := range []string{"synthetic", "observed"} {
		var out bytes.Buffer
		if err := runJEPAReplay([]string{"xyz-hyper", "jepa-replay", source}, strings.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
		t.Log(out.String())
		var r replaySummary
		if err := json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		if r.Rows != 3 || r.DeclaredSource != source || r.Covered != 1 || r.Reflexes != 0 ||
			r.Recorded != [6]int{1, 2} || r.Plans[0] < 2 || math.Abs(r.OnlineMSE-want) > 1e-12 || math.Abs(r.FrozenMSE-wantFrozen) > 1e-12 {
			t.Fatalf("unexpected summary %+v; want %g / %g", r, want, wantFrozen)
		}
	}
}

func TestJEPAReplayReflexAndUsage(t *testing.T) {
	var out bytes.Buffer
	args := []string{"xyz-hyper", "jepa-replay"}
	for _, bad := range [][]string{args, append(args, "unknown"), append(args, "synthetic", "extra")} {
		if runJEPAReplay(bad, nil, &out) == nil {
			t.Fatal("accepted invalid arguments")
		}
	}
	if runJEPAReplay(append(args, "--help"), nil, &out) != nil || !strings.Contains(out.String(), replayUsage) {
		t.Fatal("help unavailable")
	}
	out.Reset()
	input := strings.Replace(replayRow(5), "0.5,0.5,0.5,0.5", "0.5,0.5,0.5,0.1", 1)
	if err := runJEPAReplay(append(args, "synthetic"), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	var r replaySummary
	if json.Unmarshal(out.Bytes(), &r) != nil || r.Covered != 0 || r.Reflexes != 1 || r.Plans[5] != 1 || r.OnlineMSE != r.FrozenMSE {
		t.Fatal(out.String())
	}
}

func TestJEPAReplayRejectsIncompleteOrAmbiguousData(t *testing.T) {
	args := []string{"xyz-hyper", "jepa-replay", "observed"}
	var out bytes.Buffer
	if runJEPAReplay(args, strings.NewReader(""), &out) == nil || out.Len() != 0 {
		t.Fatal("empty input scored")
	}
	row := replayRow(1)
	replace := func(old, new string) string { return strings.Replace(row, old, new, 1) }
	for i, bad := range []string{
		"\n", "[]", "{}", "{", strings.TrimSpace(row) + " {}", strings.Repeat("X", 65537),
		replayRow(-1), replayRow(6), replace(`"action":1`, `"action":null`),
		replace(`"action":1,`, ""), replace(`"action":1`, `"action":1,"action":2`),
		replace(`"prev"`, `"private_value"`), replace("0.5", "null"), replace("0.5", "1.1"),
		replace("-0.1", "1e999"), replace("0.5,", ""), replace("0.5,", "0,0,"),
		replace(replayNext, "null"), replace(replayNext, "[0]"),
	} {
		err := runJEPAReplay(args, strings.NewReader(row+bad), &out)
		if err == nil || out.Len() != 0 || !strings.Contains(err.Error(), "line 2") || strings.Contains(err.Error(), "private_value") {
			t.Errorf("case %d: %v, output %q", i, err, out.String())
		}
	}
}
