package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 文字对比度不低于 WCAG AA（正文 4.5:1）。只判 CSS 里能静态算出的组合：
// 同一条规则里同时写了 color 和 background 的，以及下面列出的"某类文字放在某种底上"。
// 半透明色、渐变、悬停/聚焦态和占位文字要真浏览器取色才算得准，不在这里。

var (
	cssRuleRe = regexp.MustCompile(`(?m)^\s*([^{}@\n]+?)\s*\{([^{}]*)\}`)
	cssVarRe  = regexp.MustCompile(`--([\w-]+):\s*(#[0-9a-fA-F]{3,6})`)
)

// 文字规则 → 它实际所在的底（来自页面结构：条目直接放在页面上）。
var studioTextOnSurface = [][2]string{
	{".sub", "body"}, {".sub", ".card"}, {".sub", ".box"}, {".meta", "body"}, {".msg", "body"}, {".msg", ".card"}, {".text", "body"},
	{".item.old > .item-body > .text", "body"}, {"button.quiet", "body"}, {"button.quiet", ".tip"}, {".headrow strong", "body"},
}

func studioCSS(t *testing.T) (map[string]map[string]string, map[string]string) {
	t.Helper()
	start, end := strings.Index(studioMarkup, "<style>"), strings.Index(studioMarkup, "</style>")
	if start < 0 || end < start {
		t.Fatal("studio markup has no <style> block")
	}
	css := studioMarkup[start+len("<style>") : end]
	vars := map[string]string{}
	for _, m := range cssVarRe.FindAllStringSubmatch(css, -1) {
		vars[m[1]] = m[2]
	}
	rules := map[string]map[string]string{}
	for _, m := range cssRuleRe.FindAllStringSubmatch(css, -1) {
		decls := map[string]string{}
		for _, d := range strings.Split(m[2], ";") {
			if k, v, ok := strings.Cut(d, ":"); ok {
				decls[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
		for _, sel := range strings.Split(m[1], ",") {
			sel = strings.TrimSpace(sel)
			if rules[sel] == nil {
				rules[sel] = map[string]string{}
			}
			for k, v := range decls {
				rules[sel][k] = v
			}
		}
	}
	return rules, vars
}

// 解析 #rgb / #rrggbb / var(--x)，取第一个词；半透明或算不出的返回 false。
func cssColor(v string, vars map[string]string) (string, bool) {
	f := strings.Fields(v)
	if len(f) == 0 {
		return "", false
	}
	v = f[0]
	if strings.HasPrefix(v, "var(--") && strings.HasSuffix(v, ")") {
		v = vars[strings.TrimSuffix(strings.TrimPrefix(v, "var(--"), ")")]
	}
	if len(v) == 4 && v[0] == '#' {
		v = "#" + strings.Repeat(v[1:2], 2) + strings.Repeat(v[2:3], 2) + strings.Repeat(v[3:4], 2)
	}
	return v, regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(v)
}

func relLuminance(hex string) float64 {
	var c [3]float64
	for i := range c {
		n, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		s := float64(n) / 255
		if s <= 0.03928 {
			c[i] = s / 12.92
		} else {
			c[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func contrastRatio(a, b string) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func TestStudioTextContrastAA(t *testing.T) {
	rules, vars := studioCSS(t)
	bg := func(sel string) (string, bool) {
		if v, ok := rules[sel]["background"]; ok {
			return cssColor(v, vars)
		}
		return cssColor(rules[sel]["background-color"], vars)
	}
	checked := 0
	check := func(what, fg, back string) {
		checked++
		if r := contrastRatio(fg, back); r < 4.5 {
			t.Errorf("%s: %s on %s is %.2f:1, below WCAG AA 4.5:1", what, fg, back, r)
		}
	}
	for sel, d := range rules {
		fg, ok1 := cssColor(d["color"], vars)
		back, ok2 := bg(sel)
		if ok1 && ok2 {
			check(sel, fg, back)
		}
	}
	for _, p := range studioTextOnSurface {
		fg, ok1 := cssColor(rules[p[0]]["color"], vars)
		if !ok1 && p[0] == ".text" {
			fg, ok1 = cssColor(rules["body"]["color"], vars)
		}
		back, ok2 := bg(p[1])
		if !ok1 || !ok2 {
			t.Fatalf("cannot resolve %s on %s; update studioTextOnSurface", p[0], p[1])
		}
		check(p[0]+" on "+p[1], fg, back)
	}
	if checked < 10 {
		t.Fatalf("only %d colour pairs checked; the CSS parser is missing rules", checked)
	}
}
