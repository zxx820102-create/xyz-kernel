package atom

import (
	"strings"
	"unicode"
)

// isIgnorable drops zero-width and other default-ignorable or control code points from identity keys.
func isIgnorable(r rune) bool {
	if unicode.IsSpace(r) {
		return false
	}
	return unicode.In(r, unicode.Cf, unicode.Cc, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

func foldRune(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }

// normParty is the identity key for authors, reviewers, subjects and recipients:
// full NFKD (the same equivalence classes as NFKC) + simple case folding + zero-width/ignorable removal,
// canonical ordering of combining marks, whitespace runs collapsed to one space and trimmed.
// Two names are the same party iff their keys are equal.
func normParty(s string) string {
	dec := make([]rune, 0, len(s))
	for _, r := range s {
		for _, d := range appendNFKD(nil, r) {
			if !isIgnorable(d) {
				dec = append(dec, d)
			}
		}
	}
	// Order before folding: folding can turn a mark into a starter (U+0345 → ι), so both orders must agree first.
	canonicalOrder(dec)
	out := make([]rune, 0, len(dec))
	for _, r := range dec {
		if f := foldRune(r); f != r {
			out = appendNFKD(out, f)
			continue
		}
		out = append(out, r)
	}
	canonicalOrder(out)
	return strings.Join(strings.FieldsFunc(string(out), unicode.IsSpace), " ")
}

var affirmativeVerdicts = map[string]bool{
	"撑": true, "过": true, "通过": true, "支持": true, "可落": true, "可并": true,
	"pass": true, "passed": true, "ok": true, "yes": true, "approve": true, "approved": true, "verified": true,
}

// verdictHead returns the leading verdict word, cut at whitespace or an opening bracket/clause mark.
func verdictHead(verdict string) string {
	v := normParty(verdict)
	if i := strings.IndexAny(v, " ([{【〔「,;:、。"); i >= 0 {
		v = v[:i]
	}
	return v
}

// isAffirmativeVerdict accepts only an explicit affirmative word as the whole head (撑、过、pass…),
// optionally followed by a bracketed note. Prefix matches such as 过不了、支持不足、pass? no are rejected,
// and so is any verdict whose text carries an explicit negative/partial marker.
func isAffirmativeVerdict(verdict string) bool {
	if !affirmativeVerdicts[verdictHead(verdict)] {
		return false
	}
	v := normParty(verdict)
	for _, neg := range []string{"不撑", "半撑", "不过", "不通过", "不落", "驳回", "否决", "存疑", "待复核", "待定", "部分", "reject", "fail", "partial"} {
		if strings.Contains(v, neg) {
			return false
		}
	}
	return true
}
