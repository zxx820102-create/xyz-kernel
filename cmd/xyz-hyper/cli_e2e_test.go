package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCLISubcommandsDarkMatterIllumination exercises the core CLI engines (genome, holo,
// scan, evolve, map) directly inside `go test -race -cover ./cmd/xyz-hyper` so the CLI layer
// itself has zero untested dark matter!
func TestCLISubcommandsDarkMatterIllumination(t *testing.T) {
	tmp := t.TempDir()

	// 1. AST CODEX-GENOME generator
	genomeOut := filepath.Join(tmp, "genome.md")
	generateCodexGenome("../..", genomeOut)
	if st, err := os.Stat(genomeOut); err != nil || st.Size() < 1000 {
		t.Fatalf("genome output missing/small: err=%v", err)
	}

	// 2. AST Holographic Causal & Complexity Graph + Blast-Radius Query
	holoOut := filepath.Join(tmp, "holo.md")
	runHoloCausalGraph("../..", "", holoOut)
	if st, err := os.Stat(holoOut); err != nil || st.Size() < 500 {
		t.Fatalf("holo output missing/small: err=%v", err)
	}
	runHoloCausalGraph("../..", "OpenMmapIndex", holoOut)

	// 3. Live Visual Architecture Map generator
	mapOut := filepath.Join(tmp, "map.html")
	generateLiveArchitectureMap([]string{"../.."}, mapOut)
	if st, err := os.Stat(mapOut); err != nil || st.Size() < 2000 {
		t.Fatalf("map output missing/small: err=%v", err)
	}

	// 4. Evolution Compass & 5-Spectrum Holographic Scanner
	runEvolutionCompass()
	runFiveSpectrumHolographicScan()
}
