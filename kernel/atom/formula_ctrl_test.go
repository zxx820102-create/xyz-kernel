package atom

import (
	"testing"
	"unicode"
)

func hasTerminalControl(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return true
		}
	}
	return false
}

// REVIEW-ATOM1-1 (claude-drain rev1): ESC[2J, OSC titles, U+2028 and RLO reached the terminal via atom view.
func TestFormulaStripsTerminalControls(t *testing.T) {
	a := Atom{From: "a\u2028b\u202e", FromKind: "概\x1b]0;title\x07念", To: "c\vd\x1b[2J\u0085e\u2029\u009b", ToKind: "x\u200dy",
		Relation: "未知\x1b[31m", Nature: "假说", Consent: &Consent{Visibility: "public\x1b[0m"}}
	if f := a.Formula(); hasTerminalControl(f) {
		t.Errorf("formula keeps control runes: %q", f)
	}
	if s := SafeText("x\x1b[2Jy\tz\u202e"); s != "x[2Jy z" {
		t.Errorf("SafeText=%q", s)
	}
}
