package atom

import (
	"fmt"
	"strings"
	"time"
)

// BondStrength classifies a stick's load-bearing strength from verifiable provenance.
// It validates the Atom first; invalid Atoms are downgraded to 弱键 and never promoted to 强键.
func (a Atom) BondStrength() string {
	if a.Validate() != nil {
		return "弱键"
	}
	if a.Nature == "比喻" || a.Relation == "启发类比" || a.Relation == "未知" || a.Relation == "发愿" {
		return "氢键"
	}
	if a.Nature == "事实" && normParty(a.Author) != "" && hasSubstantiveEvidence(a.Evidence) {
		for _, c := range a.Checks {
			if isNamedNonAuthor(a.Author, c.Reviewer) && isAffirmativeVerdict(c.Verdict) {
				return "强键"
			}
		}
	}
	return "弱键"
}

// EffectiveBondStrength applies two real-world metabolic & anti-Sybil rules on top of BondStrength:
// (1) multi-reviewer quorum: if minReviewers > 1, requires that many distinct named affirmative non-author reviewers;
// (2) knowledge half-life: non-law/non-math 强键 older than maxAge decay to 弱键 for re-verification.
func (a Atom) EffectiveBondStrength(now time.Time, maxAge time.Duration, minReviewers int) string {
	base := a.BondStrength()
	if base != "强键" {
		return base
	}
	if minReviewers > 1 {
		distinct := map[string]bool{}
		for _, c := range a.Checks {
			if isNamedNonAuthor(a.Author, c.Reviewer) && isAffirmativeVerdict(c.Verdict) {
				distinct[normParty(c.Reviewer)] = true
			}
		}
		if len(distinct) < minReviewers {
			return "弱键"
		}
	}
	if maxAge > 0 && a.Relation != "物理因果" && a.Relation != "数学推导" {
		// Freshness must be provable: empty, unparsable or future RecordedAt cannot stay 强键.
		if rec := parseAtomTime(a.RecordedAt); rec.IsZero() || rec.After(now) || now.Sub(rec) > maxAge {
			return "弱键"
		}
	}
	return "强键"
}

func parseAtomTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func escapeFormulaToken(s string) string {
	r := strings.NewReplacer("\r", " ", "\n", " ", "[", "\\[", "]", "\\]", ":", "\\:", "==>", "\\=\\=>", "-->", "\\-\\->", "~~>", "\\~\\~>")
	return r.Replace(s)
}

func formatNode(kind, name string) string {
	if kind != "" {
		return "[" + escapeFormulaToken(kind) + ":" + escapeFormulaToken(name) + "]"
	}
	return "[" + escapeFormulaToken(name) + "]"
}

// Formula renders an Atom as a display-only, non-reversible single-line ball-and-stick summary.
// Do NOT use Formula as a storage or interchange format (use JSONL instead).
func (a Atom) Formula() string { return a.FormulaWithBond(a.BondStrength()) }

// FormulaWithBond renders the same display line with a caller-computed bond (e.g. EffectiveBondStrength).
func (a Atom) FormulaWithBond(bond string) string {
	arrow := "--(" + a.Relation + "|" + bond + ")-->"
	switch bond {
	case "强键":
		arrow = "==(" + a.Relation + "|" + bond + ")==>"
	case "氢键":
		arrow = "~~(" + a.Relation + "|" + bond + ")~~>"
	}
	meta := fmt.Sprintf("{ev:%d chk:%d", len(a.Evidence), len(a.Checks))
	if a.Consent != nil && a.Consent.Visibility != "" {
		meta += " vis:" + a.Consent.Visibility
	}
	meta += "}"
	return formatNode(a.FromKind, a.From) + " " + arrow + " " + formatNode(a.ToKind, a.To) + " " + meta
}
