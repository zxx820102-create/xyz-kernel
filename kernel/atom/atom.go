package atom

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	allowedRelations = map[string]bool{"物理因果": true, "调节": true, "历史继承": true, "数学推导": true, "证据支持": true, "启发类比": true, "发愿": true, "未知": true}
	allowedNatures   = map[string]bool{"事实": true, "假说": true, "比喻": true, "规约": true, "风险": true, "无据": true}
	allowedKinds     = map[string]bool{"人": true, "事物": true, "时刻": true, "地点": true, "概念": true, "工具": true}
	// Extensible valence table: allowed FromKind/ToKind per relation (empty kind skips check and is counted).
	relationFromKinds = map[string]map[string]bool{
		"物理因果": {"事物": true, "概念": true, "工具": true, "人": true},
		"调节":   {"事物": true, "概念": true, "工具": true, "人": true},
		"历史继承": {"事物": true, "人": true, "概念": true, "工具": true},
		"数学推导": {"概念": true, "工具": true},
		"证据支持": {"事物": true, "概念": true, "工具": true, "人": true},
		"发愿":   {"人": true},
	}
	relationToKinds = map[string]map[string]bool{
		"物理因果": {"事物": true, "概念": true, "工具": true, "人": true, "地点": true},
		"调节":   {"事物": true, "概念": true, "工具": true, "人": true},
		"历史继承": {"事物": true, "人": true, "概念": true, "工具": true},
		"数学推导": {"概念": true, "工具": true},
		"证据支持": {"事物": true, "概念": true, "工具": true, "人": true, "地点": true, "时刻": true},
		"发愿":   {"概念": true, "事物": true, "人": true, "地点": true, "时刻": true, "工具": true},
	}
)

func hasSubstantiveEvidence(evs []Evidence) bool {
	for _, e := range evs {
		if strings.TrimSpace(e.Source) != "" || strings.TrimSpace(e.Quote) != "" {
			return true
		}
	}
	return false
}

// placeholderReviewers are role words, not names; they never count as a named non-author check.
var placeholderReviewers = map[string]bool{"non-author": true, "non author": true, "nonauthor": true, "非作者": true, "非作者判": true,
	"reviewer": true, "unknown": true, "未知": true, "anonymous": true, "匿名": true}

func isNamedNonAuthor(author, reviewer string) bool {
	rev := normParty(reviewer)
	if rev == "" || placeholderReviewers[rev] {
		return false
	}
	auth := normParty(author)
	if auth != "" && rev == auth {
		return false
	}
	return true
}

type Evidence struct {
	Source   string `json:"source,omitempty"`
	Revision string `json:"revision,omitempty"`
	Quote    string `json:"quote,omitempty"`
}

type Check struct {
	Reviewer string `json:"reviewer"`
	Verdict  string `json:"verdict"`
	Reason   string `json:"reason,omitempty"`
}

// Consent is slot 9: visibility (public/named/self), pass (allow/deny), retain (forever/forget-now/until YYYY-MM-DD).
type Consent struct {
	Visibility string   `json:"visibility"`
	Pass       string   `json:"pass"`
	Retain     string   `json:"retain"`
	Subject    string   `json:"subject,omitempty"`
	Recipients []string `json:"recipients,omitempty"` // named 可见时的收件人；合并/展示按 normParty 核对
}

// Atom is the common 9-slot proposition type shared by cosmos chain, wishes, and memory.
type Atom struct {
	ID         string     `json:"id"`
	From       string     `json:"from"`
	FromKind   string     `json:"from_kind,omitempty"`
	To         string     `json:"to"`
	ToKind     string     `json:"to_kind,omitempty"`
	Relation   string     `json:"relation"`
	Nature     string     `json:"nature"`
	ValidAt    string     `json:"valid_at,omitempty"`
	RecordedAt string     `json:"recorded_at,omitempty"`
	Author     string     `json:"author,omitempty"`
	Where      string     `json:"where,omitempty"`
	Scale      string     `json:"scale,omitempty"`
	Evidence   []Evidence `json:"evidence,omitempty"`
	Checks     []Check    `json:"checks,omitempty"`
	Supersedes string     `json:"supersedes,omitempty"`
	Consent    *Consent   `json:"consent,omitempty"`
}

// ForgetHook reserves the integration seam for Codex F1 physical erasure.
type ForgetHook interface{ OnForget(atomID string) error }

func (a Atom) Validate() error {
	_, err := a.ValidateWithStats()
	return err
}

// ValidateWithStats validates an Atom and reports how many valence checks were skipped due to empty Kind.
func (a Atom) ValidateWithStats() (skippedValence int, err error) {
	if !allowedRelations[a.Relation] {
		return 0, fmt.Errorf("atom: disallowed relation %q", a.Relation)
	}
	if !allowedNatures[a.Nature] {
		return 0, fmt.Errorf("atom: disallowed nature %q", a.Nature)
	}
	skippedValence, err = a.validateValence()
	if err != nil {
		return skippedValence, err
	}
	normAuthor := normParty(a.Author)
	if a.Nature == "事实" && normAuthor == "" {
		return skippedValence, errors.New("atom: 事实必须填写 Author")
	}
	affirmativeNonAuthor := 0
	for _, c := range a.Checks {
		rev := normParty(c.Reviewer)
		if strings.TrimSpace(c.Verdict) == "" && strings.TrimSpace(c.Reason) == "" {
			return skippedValence, errors.New("atom: empty check")
		}
		// An empty Reviewer is an unconfirmed check (raw source text kept); it never counts toward 事实.
		if normAuthor != "" && rev == normAuthor {
			return skippedValence, fmt.Errorf("atom: author %q cannot self-check", a.Author)
		}
		if isNamedNonAuthor(a.Author, c.Reviewer) && isAffirmativeVerdict(c.Verdict) {
			affirmativeNonAuthor++
		}
	}
	if a.Nature == "事实" && (!hasSubstantiveEvidence(a.Evidence) || affirmativeNonAuthor == 0) {
		return skippedValence, errors.New("atom: 事实缺少实质证据或肯定判非作者核，请降为假说")
	}
	if a.Consent != nil {
		if err := a.Consent.validate(); err != nil {
			return skippedValence, err
		}
	}
	return skippedValence, nil
}

func (a Atom) validateValence() (skipped int, err error) {
	for _, k := range []string{a.FromKind, a.ToKind} {
		if k != "" && !allowedKinds[k] {
			return 0, fmt.Errorf("atom: disallowed node kind %q", k)
		}
	}
	if a.FromKind == "" {
		skipped++
	} else {
		if a.Nature == "规约" && a.FromKind != "人" && a.FromKind != "工具" {
			return skipped, fmt.Errorf("atom: valence mismatch (%s cannot emit 规约)", a.FromKind)
		}
		if allow, ok := relationFromKinds[a.Relation]; ok && !allow[a.FromKind] {
			return skipped, fmt.Errorf("atom: valence mismatch (%s cannot connect via %s)", a.FromKind, a.Relation)
		}
	}
	if a.ToKind == "" {
		skipped++
	} else if allow, ok := relationToKinds[a.Relation]; ok && !allow[a.ToKind] {
		return skipped, fmt.Errorf("atom: valence mismatch (%s cannot receive %s)", a.ToKind, a.Relation)
	}
	return skipped, nil
}

func (c Consent) validate() error {
	if c.Visibility != "public" && c.Visibility != "named" && c.Visibility != "self" {
		return fmt.Errorf("atom: invalid consent visibility %q", c.Visibility)
	}
	if c.Pass != "allow" && c.Pass != "deny" {
		return fmt.Errorf("atom: invalid consent pass %q", c.Pass)
	}
	if c.Retain == "forever" || c.Retain == "forget-now" {
		return nil
	}
	if strings.HasPrefix(c.Retain, "until ") {
		if _, err := time.Parse("2006-01-02", strings.TrimPrefix(c.Retain, "until ")); err == nil {
			return nil
		}
	}
	return fmt.Errorf("atom: invalid consent retain %q", c.Retain)
}

func isPartyOf(a Atom, actor string) bool {
	na := normParty(actor)
	if na == "" {
		return false
	}
	if normParty(a.Author) != "" && na == normParty(a.Author) {
		return true
	}
	if a.Consent != nil && normParty(a.Consent.Subject) != "" && na == normParty(a.Consent.Subject) {
		return true
	}
	return false
}

func consentEqual(a, b *Consent) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Visibility != b.Visibility || a.Pass != b.Pass || a.Retain != b.Retain || a.Subject != b.Subject || len(a.Recipients) != len(b.Recipients) {
		return false
	}
	for i := range a.Recipients {
		if a.Recipients[i] != b.Recipients[i] {
			return false
		}
	}
	return true
}

func ValidateConsentChange(prev, next Atom, actor string) error {
	if consentEqual(prev.Consent, next.Consent) {
		return nil
	}
	if isPartyOf(prev, actor) {
		return nil
	}
	return fmt.Errorf("atom: only party may change consent (actor=%q)", actor)
}
