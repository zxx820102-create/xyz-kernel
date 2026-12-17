package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const replayUsage = "usage: xyz-hyper jepa-replay <observed|synthetic> < transitions.jsonl"

const replayHelp = replayUsage + `
Supply one chronological transition per line (under 64 KiB), e.g.
{"prev":[1,1,1,1,1,1,1,1,0,0,0,0,0,0,0,0],"action":0,"next":[1,1,1,1,1,1,1,1,0,0,0,0,0,0,0,0]}
Each snapshot has 8 vital channels in [0,1] then 8 finite noise channels.
Actions in index order: 0 hold, 1 compact, 2 prefetch, 3 throttle, 4 scale, 5 audit.
The source label is caller-declared. Start fresh, score the recorded action
against the next latent state before each update, compare with a frozen model.
Coverage requires an earlier hold and another action. Plans include reflexes.
No actions executed, weights saved, or causal benefit inferred.
`

func cmdJEPAReplay(args []string) {
	if err := runJEPAReplay(args, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

type replaySummary struct {
	DeclaredSource string                  `json:"declared_source"`
	Rows           int                     `json:"offline_transitions"`
	Recorded       [core.JEPAActionCnt]int `json:"recorded_counts"`
	Plans          [core.JEPAActionCnt]int `json:"pre_update_plan_counts"`
	Reflexes       int                     `json:"reflex_count"`
	Covered        int                     `json:"rows_with_prior_coverage"`
	OnlineMSE      float64                 `json:"pre_update_latent_mse"`
	FrozenMSE      float64                 `json:"untrained_latent_mse"`
}

func runJEPAReplay(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 3 {
		return errors.New(replayUsage)
	}
	switch args[2] {
	case "help", "--help", "-h":
		_, err := io.WriteString(out, replayHelp)
		return err
	case "observed", "synthetic":
	default:
		return errors.New(replayUsage)
	}
	m, frozen := core.NewJEPAWorldModel(), core.NewJEPAWorldModel()
	result := replaySummary{DeclaredSource: args[2]}
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		step, err := decodeTransition(scanner.Bytes())
		if err != nil {
			return fmt.Errorf("jepa-replay line %d: %w", result.Rows+1, err)
		}
		if err := result.scoreAndLearn(step, m, frozen); err != nil {
			return fmt.Errorf("jepa-replay line %d: %w", result.Rows+1, err)
		}
	}
	if scanner.Err() != nil {
		return fmt.Errorf("jepa-replay line %d: read failed or line too long", result.Rows+1)
	}
	if result.Rows == 0 {
		return errors.New("jepa-replay: no transitions")
	}
	result.OnlineMSE /= float64(result.Rows) * core.JEPALatentDim
	result.FrozenMSE /= float64(result.Rows) * core.JEPALatentDim
	return json.NewEncoder(out).Encode(result)
}

type replayStep struct {
	prev, next core.OrganSnapshot
	action     core.OrganAction
}

// Only the recorded action has an observed outcome. The hypothetical plan
// is counted separately and never used as the label for an update.
func (r *replaySummary) scoreAndLearn(step replayStep, m, frozen *core.JEPAWorldModel) error {
	plan, _, reflex, covered := m.PlanWithHonesty(step.prev)
	context := m.EncodeContext(step.prev)
	prediction := m.PredictLatent(context, step.action)
	baseline := frozen.PredictLatent(context, step.action)
	target := m.EncodeTarget(step.next)
	r.OnlineMSE += core.LatentEnergy(prediction, target)
	r.FrozenMSE += core.LatentEnergy(baseline, target)
	r.Rows++
	r.Recorded[step.action]++
	r.Plans[plan]++
	if reflex {
		r.Reflexes++
	}
	if covered {
		r.Covered++
	}
	if math.IsNaN(m.ObserveTransition(step.prev, step.next, step.action)) {
		return errors.New("model rejected transition")
	}
	return nil
}

// Reject duplicate fields, missing or null values and implicit zero-padding
// of short JSON arrays. Never echo input values in diagnostics.
func decodeTransition(raw []byte) (replayStep, error) {
	var step replayStep
	bad := errors.New("expected JSON object with prev, action and next exactly once")
	if !json.Valid(raw) {
		return step, bad
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, _ := d.Token(); tok != json.Delim('{') {
		return step, bad
	}
	seen := make(map[any]bool)
	for d.More() {
		key, _ := d.Token()
		if seen[key] {
			return step, bad
		}
		seen[key] = true
		switch key {
		case "action":
			var a *core.OrganAction
			if d.Decode(&a) != nil || a == nil || *a < 0 || *a >= core.JEPAActionCnt {
				return step, errors.New("action must be an integer in [0,5]")
			}
			step.action = *a
		case "prev", "next":
			x, err := decodeSnapshot(d)
			if err != nil {
				return step, err
			}
			if key == "prev" {
				step.prev = x
			} else {
				step.next = x
			}
		default:
			return step, bad
		}
	}
	if len(seen) != 3 {
		return step, bad
	}
	return step, nil
}

func decodeSnapshot(d *json.Decoder) (core.OrganSnapshot, error) {
	var x core.OrganSnapshot
	var values []*float64
	if d.Decode(&values) != nil || len(values) != len(x) {
		return x, errors.New("snapshot requires 16 finite numbers")
	}
	for i, v := range values {
		if v == nil || (i < 8 && (*v < 0 || *v > 1)) {
			return x, errors.New("expected 8 vital values in [0,1] then 8 noise values")
		}
		x[i] = *v
	}
	return x, nil
}
