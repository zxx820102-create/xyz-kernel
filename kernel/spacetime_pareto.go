package kernel

import "math"

// round4 rounds to 4 decimal places; shared by the pareto tuners and the compressed-DAG/merkle-sync receipts.
func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
