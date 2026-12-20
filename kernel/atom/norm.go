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

// verdictNoteBrackets are the bracket pairs a verdict note may use (after NFKD, （） is ().
var verdictNoteBrackets = [][2]string{{"(", ")"}, {"[", "]"}, {"【", "】"}, {"〔", "〕"}}

// splitVerdict cuts the normalized verdict into its head word (letters/digits only) and an optional note.
// ok is false unless the head is followed by nothing or by exactly one whole bracketed note.
func splitVerdict(verdict string) (head, note string, ok bool) {
	v := normParty(verdict)
	i := strings.IndexFunc(v, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if i < 0 {
		return v, "", true
	}
	head, rest := v[:i], strings.TrimSpace(v[i:])
	if rest == "" {
		return head, "", true
	}
	for _, p := range verdictNoteBrackets {
		inner, found := strings.CutPrefix(rest, p[0])
		if !found || !strings.HasSuffix(inner, p[1]) {
			continue
		}
		inner = inner[:len(inner)-len(p[1])]
		if strings.ContainsAny(inner, "()[]【】〔〕") {
			return head, "", false
		}
		return head, inner, true
	}
	return head, "", false
}

var (
	negativeVerdictMarks = []string{"不撑", "半撑", "不过", "不通过", "不落", "驳回", "否决", "存疑", "待复核", "待定", "部分", "reject", "fail", "partial"}
	negativeNoteRunes    = "不没未否但驳拒疑半撤"
	negativeNoteWords    = map[string]bool{"no": true, "not": true, "nope": true, "never": true, "but": true, "wrong": true, "however": true, "except": true, "deny": true, "denied": true}
)

// isAffirmativeVerdict accepts only an explicit affirmative word (撑、过、pass…) followed by nothing or by one
// whole bracketed note such as 过（Haiku）. Anything else after the head (过 不了、pass no、支持，但…、过。) is
// rejected, and so is any negative/partial marker in the verdict or a negating word inside the note.
func isAffirmativeVerdict(verdict string) bool {
	head, note, ok := splitVerdict(verdict)
	if !ok || !affirmativeVerdicts[head] {
		return false
	}
	v := normParty(verdict)
	for _, neg := range negativeVerdictMarks {
		if strings.Contains(v, neg) {
			return false
		}
	}
	if strings.ContainsAny(note, negativeNoteRunes) {
		return false
	}
	for _, w := range strings.FieldsFunc(note, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if negativeNoteWords[w] {
			return false
		}
	}
	return true
}

// checkAffirms is the only test of whether a check affirms its atom. The verdict must be an explicit
// affirmative word (isAffirmativeVerdict); a bracketed note is then allowed only when it names this check's
// own reviewer (过（Haiku）by Haiku). Any other note — 过（有误）、pass (invalid)、过（两位 Haiku）、an empty
// 过（） — makes the check not affirmative: a note list of negations can never be complete, so we only lower.
func checkAffirms(c Check) bool {
	if !isAffirmativeVerdict(c.Verdict) {
		return false
	}
	head, note, _ := splitVerdict(c.Verdict)
	if note == "" {
		return normParty(c.Verdict) == head
	}
	return normParty(note) == normParty(c.Reviewer)
}
