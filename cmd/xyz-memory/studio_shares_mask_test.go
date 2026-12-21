package main

import (
	"strings"
	"testing"
)

// PR #50: the recovery shares are blurred until hovered or focused. Two things
// the first version missed: (1) the explanation sits in the translated titles
// (applyLang overwrites the static title on load), (2) a div without tabindex
// never gets focus, so keyboard and touch users could not reveal a share.

func TestStudioSharesBlurCanBeRevealedByKeyboardAndTouch(t *testing.T) {
	if !strings.Contains(studioMarkup, "#sharesOut .item { filter:blur(") {
		t.Fatal("shares are no longer blurred by default")
	}
	if !strings.Contains(studioMarkup, "#sharesOut .item:focus-within") || !strings.Contains(studioMarkup, "#sharesOut .item:hover") {
		t.Fatal("blur must lift on hover and on focus")
	}
	line := ""
	for _, l := range strings.Split(studioScriptLogic, "\n") {
		if strings.Contains(l, "createElement('div')") && strings.Contains(l, "Share #") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("cannot find where shares are rendered")
	}
	if !strings.Contains(line, "tabIndex = 0") {
		t.Fatalf("a share must be focusable (tabIndex = 0), otherwise :focus-within never fires: %s", line)
	}
}

func TestStudioKeyWizTitleTellsHowToRevealInBothLanguages(t *testing.T) {
	// The page runs t.keyWizTitle through applyLang on load, so this is the text
	// people actually read; the static HTML title is overwritten.
	var zh, en string
	for _, l := range strings.Split(studioScript, "\n") {
		if i := strings.Index(l, "keyWizTitle: '"); i >= 0 {
			if zh == "" {
				zh = l
			} else {
				en = l
			}
		}
	}
	if zh == "" || en == "" {
		t.Fatalf("expected a zh and an en keyWizTitle, got %q / %q", zh, en)
	}
	if !strings.Contains(zh, "点一下") || !strings.Contains(zh, "才显示") {
		t.Fatalf("zh title must say how to show a share: %s", zh)
	}
	if !strings.Contains(en, "click, tap or hover") {
		t.Fatalf("en title must say how to show a share: %s", en)
	}
	if !strings.Contains(studioMarkup, "点一下或把鼠标移到某一份上才显示") {
		t.Fatal("the static title should say the same as the zh dictionary entry")
	}
}
