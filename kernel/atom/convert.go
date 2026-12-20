package atom

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type PublicWish struct {
	ID, Text, CreatedAt string
	Hearts              int
}

// VaultRecord mirrors cmd/xyz-memory's vaultSearchItem (ID/Source/Role/Text/Volume).
type VaultRecord struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Role   string `json:"role"`
	Text   string `json:"text"`
	Volume string `json:"volume"`
}

// SpiralCapsule mirrors trispiral.WisdomCapsule without importing trispiral (zero circular deps).
type SpiralCapsule struct {
	ID, Tier, Domain, AuthorID, Problem, Method, Counterexample, VerifiedBy string
	ABGainPct                                                               float64
}

// SpiralFailure mirrors trispiral.FailedLesson so rejected promotions stay as immune-memory Atoms.
type SpiralFailure struct {
	CapsuleID, Domain, Reason string
}

// chainReviewer reads a reviewer name only from the exact form "判词（名字）" / "判词(名字)" where the
// bracket holds one clean name (letters, digits, - _ . :, no spaces, no 非/不 prefix). Anything else
// ("非 Codex 核", "pB 转述，Haiku 核", "Haiku 两家…：过") cannot be confirmed and yields "".
func chainReviewer(col13 string) string {
	s := strings.TrimSpace(col13)
	open := strings.IndexAny(s, "（(")
	if open <= 0 {
		return ""
	}
	inner := s[open:]
	_, w := utf8.DecodeRuneInString(inner)
	inner = inner[w:]
	if !strings.HasSuffix(inner, "）") && !strings.HasSuffix(inner, ")") {
		return ""
	}
	_, w = utf8.DecodeLastRuneInString(inner)
	name := inner[:len(inner)-w]
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.HasPrefix(name, "非") || strings.HasPrefix(name, "不") {
		return ""
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_.:", r) {
			return ""
		}
	}
	return name
}

// FromChainRow converts a 16-column COSMOS-TIME TSV row plus optional rel.tsv class.
// Column 13 (非作者判) and 14 (判词理由) are kept verbatim in one Check; the reviewer is set only when
// chainReviewer can confirm it. The row has no author column, so it can never be 事实: "原句直说"
// rows become 假说 (the card's downgrade rule) and the raw grade stays readable in the Check.
func FromChainRow(cols []string, relOverride string) Atom {
	get := func(i int) string {
		if i < len(cols) {
			return strings.TrimSpace(cols[i])
		}
		return ""
	}
	id := get(1)
	if seg := get(0); seg != "" {
		id = seg + "/" + id
	}
	rel := strings.TrimSpace(relOverride)
	if !allowedRelations[rel] {
		rel = "未知"
	}
	var ev []Evidence
	if src, rev, q := get(8), get(9), get(15); src != "" || q != "" {
		ev = []Evidence{{Source: src, Revision: rev, Quote: q}}
	}
	var checks []Check
	if verdict, reason := get(12), get(13); verdict != "" || reason != "" {
		checks = []Check{{Reviewer: chainReviewer(verdict), Verdict: verdict, Reason: reason}}
	}
	nature := "无据"
	switch g := get(10); {
	case strings.HasPrefix(g, "原句直说"), strings.HasPrefix(g, "假说"), strings.HasPrefix(g, "预测"), strings.HasPrefix(g, "我们推断"):
		nature = "假说"
	}
	return Atom{
		ID: id, From: get(2), To: get(3), Relation: rel, Nature: nature,
		ValidAt: get(6), Scale: get(7), Evidence: ev, Checks: checks,
	}
}

// FromWish converts a public wishing-wall entry without fabricating From/Kind/Nature/Retain.
func FromWish(w PublicWish) Atom {
	return Atom{
		ID: w.ID, To: w.Text, Relation: "发愿", Nature: "无据",
		ValidAt: w.CreatedAt, RecordedAt: w.CreatedAt,
	}
}

// FromVaultRecord converts an in-memory vaultSearchItem without writing to disk or fabricating defaults.
// Unmappable fields (From, FromKind, ToKind, Nature, Retain) are left empty or 无据.
func FromVaultRecord(r VaultRecord) Atom {
	var ev []Evidence
	if src := strings.TrimSpace(r.Source); src != "" {
		ev = []Evidence{{Source: src}}
	}
	return Atom{
		ID: r.ID, To: r.Text, Relation: "未知", Nature: "无据",
		Where: r.Volume, Evidence: ev,
	}
}

// FromWisdomCapsule maps a Small/Medium/Large trispiral capsule into the 9-slot Atom model:
// small-xyz stays a private 弱键 假说; medium/large-xyz with non-author verification + evidence upgrades to 强键 事实.
func FromWisdomCapsule(c SpiralCapsule) Atom {
	tier := strings.TrimSpace(c.Tier)
	if tier == "" {
		tier = "small-xyz"
	}
	var ev []Evidence
	if q := strings.TrimSpace(c.Counterexample); q != "" || c.ABGainPct != 0 {
		if c.ABGainPct != 0 {
			if q != "" {
				q = fmt.Sprintf("%s (ab_gain=%.1f%%)", q, c.ABGainPct)
			} else {
				q = fmt.Sprintf("ab_gain=%.1f%%", c.ABGainPct)
			}
		}
		ev = []Evidence{{Source: "trispiral:" + tier, Quote: q}}
	}
	nature := "假说"
	var checks []Check
	rev := strings.TrimSpace(c.VerifiedBy)
	author := strings.TrimSpace(c.AuthorID)
	if author != "" && isNamedNonAuthor(author, rev) && hasSubstantiveEvidence(ev) {
		nature = "事实"
		checks = []Check{{Reviewer: rev, Verdict: "过"}}
	}
	consent := &Consent{Visibility: "self", Pass: "deny", Retain: "forever", Subject: author}
	if tier != "small-xyz" && nature == "事实" {
		consent.Visibility = "public"
		consent.Pass = "allow"
	}
	return Atom{
		ID: c.ID, From: c.Problem, FromKind: "概念", To: c.Method, ToKind: "工具",
		Relation: "证据支持", Nature: nature, Author: author, Where: c.Domain, Scale: tier,
		Evidence: ev, Checks: checks, Consent: consent,
	}
}

// FromFailedLesson maps a rejected trispiral promotion into a 风险 immune-memory Atom.
func FromFailedLesson(f SpiralFailure) Atom {
	var ev []Evidence
	if r := strings.TrimSpace(f.Reason); r != "" {
		ev = []Evidence{{Source: "trispiral:failed-lesson", Quote: r}}
	}
	return Atom{
		ID: "fail/" + strings.TrimSpace(f.CapsuleID), From: f.CapsuleID, FromKind: "概念",
		To: f.Reason, ToKind: "概念", Relation: "证据支持", Nature: "风险",
		Where: f.Domain, Scale: "medium-xyz", Evidence: ev,
		Consent: &Consent{Visibility: "public", Pass: "allow", Retain: "forever"},
	}
}
