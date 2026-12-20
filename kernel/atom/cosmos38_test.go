package atom

import (
	"os"
	"strings"
	"testing"
)

// TestCosmos38CoverageTable reproducibly computes the honest 9-slot fill rate and bond counts
// for the 38-step cosmos chain cross-referenced with kernel/chain/rel.tsv.
// Set COSMOS_TIME_TSV to override the read-only COSMOS-TIME-ro-1219.tsv path.
func TestCosmos38CoverageTable(t *testing.T) {
	relBytes, err := os.ReadFile("../chain/rel.tsv")
	if err != nil {
		t.Skipf("rel.tsv unavailable: %v", err)
	}
	cosmosPath := os.Getenv("COSMOS_TIME_TSV")
	if cosmosPath == "" {
		t.Skip("COSMOS_TIME_TSV not set; skipping external 38-step cross-reference")
	}
	cosmosBytes, err := os.ReadFile(cosmosPath)
	if err != nil {
		t.Skipf("COSMOS-TIME TSV unavailable at %s: %v", cosmosPath, err)
	}
	type pair struct{ seg, key string }
	byKey := map[pair][]string{}
	for i, line := range strings.Split(strings.ReplaceAll(string(cosmosBytes), "\r\n", "\n"), "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) >= 2 {
			byKey[pair{strings.TrimSpace(cols[0]), strings.TrimSpace(cols[1])}] = cols
		}
	}
	var total, fromTo, relNonUnk, nFact, nHypo, nNoEv, validAt, scale, ev, chkRaw, chkNamed, chkAff, strong, weak, hbond, valPass, valSkip int
	for i, line := range strings.Split(strings.ReplaceAll(string(relBytes), "\r\n", "\n"), "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		rc := strings.Split(line, "\t")
		if len(rc) < 3 {
			continue
		}
		cols, ok := byKey[pair{strings.TrimSpace(rc[0]), strings.TrimSpace(rc[1])}]
		if !ok {
			t.Fatalf("missing COSMOS-TIME row for %s/%s", rc[0], rc[1])
		}
		total++
		a := FromChainRow(cols, rc[2])
		if a.From != "" && a.To != "" {
			fromTo++
		}
		if a.Relation != "未知" {
			relNonUnk++
		}
		switch a.Nature {
		case "事实":
			nFact++
		case "假说":
			nHypo++
		case "无据":
			nNoEv++
		}
		if a.ValidAt != "" {
			validAt++
		}
		if a.Scale != "" {
			scale++
		}
		if hasSubstantiveEvidence(a.Evidence) {
			ev++
		}
		if len(a.Checks) > 0 {
			chkRaw++
			for _, c := range a.Checks {
				if isNamedNonAuthor("", c.Reviewer) {
					chkNamed++
					if isAffirmativeVerdict(c.Verdict) {
						chkAff++
					}
				}
			}
		}
		sk, verr := a.ValidateWithStats()
		valSkip += sk
		if verr == nil {
			valPass++
		}
		switch a.BondStrength() {
		case "强键":
			strong++
		case "氢键":
			hbond++
		default:
			weak++
		}
	}
	if total != 38 {
		t.Fatalf("expected 38 rel rows, got %d", total)
	}
	// 链行没有作者列：转换器不得产出 事实/强键，且每条都要能过 Validate（REVIEW-ATOM1-3 转换项）。
	if valPass != total || nFact != 0 || strong != 0 {
		t.Fatalf("converter honesty: validatePass=%d/%d fact=%d strong=%d", valPass, total, nFact, strong)
	}
	t.Logf("38-step honest table: total=%d fromTo=%d relNonUnk=%d nature(fact=%d hypo=%d noEv=%d) validAt=%d scale=%d evidence=%d checks(raw=%d named=%d affNamed=%d) validatePass=%d valenceSkipped=%d bonds(strong=%d weak=%d hbond=%d)",
		total, fromTo, relNonUnk, nFact, nHypo, nNoEv, validAt, scale, ev, chkRaw, chkNamed, chkAff, valPass, valSkip, strong, weak, hbond)
}
