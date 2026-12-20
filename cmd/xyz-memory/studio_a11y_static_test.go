package main

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// 最弱的人也能用：Studio 页面里能静态判定的四件事，每次改页面都自动核一遍。
// 只看源码里的 HTML/CSS/JS 字符串，不开浏览器。需要真浏览器才能判的
// （读屏器实际朗读、焦点顺序、悬停/聚焦态和占位文字的对比度、缩放到 200% 是否错位）
// 不在这里，写在 DONE 报告里。

var (
	a11yControlRe = regexp.MustCompile(`<(button|input|select|textarea)\b([^>]*)>`)
	a11yIDRe      = regexp.MustCompile(`\bid="([^"]+)"`)
	a11yCreateRe  = regexp.MustCompile(`(?:const|let|var) (\w+) = document\.createElement\([\x27"](button|input|select|textarea|label)[\x27"]\)`)
	a11yClickRe   = regexp.MustCompile(`\$\('(\w+)'\)\.(onclick|onkeydown) =`)
	a11yVarClick  = regexp.MustCompile(`\b(\w+)\.onclick =`)
)

func a11yAttr(attrs, name string) (string, bool) {
	m := regexp.MustCompile(`\b` + name + `="([^"]*)"`).FindStringSubmatch(attrs)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// 每个按钮、输入框、下拉框都有读屏器能念的名字；占位文字不算名字。
func TestStudioEveryControlHasName(t *testing.T) {
	for _, m := range a11yControlRe.FindAllStringSubmatchIndex(studioMarkup, -1) {
		tag, attrs := studioMarkup[m[2]:m[3]], studioMarkup[m[4]:m[5]]
		id, _ := a11yAttr(attrs, "id")
		if label, ok := a11yAttr(attrs, "aria-label"); ok && strings.TrimSpace(label) != "" {
			continue
		}
		if tag == "button" {
			end := strings.Index(studioMarkup[m[1]:], "</button>")
			if end > 0 && strings.TrimSpace(studioMarkup[m[1]:m[1]+end]) != "" {
				continue
			}
			t.Fatalf("button #%s has no text and no aria-label", id)
		}
		if strings.Contains(attrs, "type=\"file\"") && strings.Contains(attrs, " hidden") &&
			strings.Contains(studioScript, "$('"+id+"').click()") {
			continue // 隐藏的文件框由一个有名字的按钮打开
		}
		if id != "" && strings.Contains(studioMarkup, `<label for="`+id+`"`) {
			continue
		}
		t.Fatalf("<%s id=%q> has no aria-label or <label for>; a screen reader cannot name it", tag, id)
	}
	// 脚本里新建的控件：要有文字、aria-label，或被放进一个 <label>。
	labels := map[string]bool{}
	for _, m := range a11yCreateRe.FindAllStringSubmatch(studioScript, -1) {
		if m[2] == "label" {
			labels[m[1]] = true
		}
	}
	for _, m := range a11yCreateRe.FindAllStringSubmatch(studioScript, -1) {
		v := m[1]
		if m[2] == "label" || strings.Contains(studioScript, v+".textContent = ") ||
			strings.Contains(studioScript, v+".setAttribute('aria-label', ") {
			continue
		}
		wrapped := false
		for l := range labels {
			wrapped = wrapped || regexp.MustCompile(l+`\.append\([^)]*\b`+v+`\b`).MatchString(studioScript)
		}
		if !wrapped {
			t.Fatalf("script creates <%s> %s without text, aria-label or <label>", m[2], v)
		}
	}
}

// 写进标记里的名字也要跟着语言切换，并且中英两份都在。
func TestStudioNamesFollowLanguage(t *testing.T) {
	for _, m := range a11yControlRe.FindAllStringSubmatch(studioMarkup, -1) {
		id, _ := a11yAttr(m[2], "id")
		if _, ok := a11yAttr(m[2], "aria-label"); !ok || id == "" {
			continue
		}
		key := regexp.MustCompile(`\$\('` + id + `'\)\.setAttribute\('aria-label', t\.(\w+)\)`).FindStringSubmatch(studioScript)
		if key == nil {
			t.Fatalf("#%s aria-label is not updated by applyLang", id)
		}
		if n := len(regexp.MustCompile(`(?m)^\s*`+regexp.QuoteMeta(key[1])+`:\s`).FindAllStringIndex(studioScript, -1)); n != 2 {
			t.Fatalf("i18n key %s found %d times, want zh and en", key[1], n)
		}
	}
}

// 只用键盘也能走完：没有负 tabindex，所有点击目标都是真按钮/输入框，焦点有可见轮廓。
func TestStudioKeyboardReachable(t *testing.T) {
	for _, bad := range []string{`tabindex="-`, "tabIndex = -", "setAttribute('tabindex', '-", "outline:none", "outline:0", "outline: none"} {
		if strings.Contains(studioHTML, bad) {
			t.Fatalf("found %q: hides a control from keyboard users or removes the focus ring", bad)
		}
	}
	if !strings.Contains(studioMarkup, "button:focus-visible") {
		t.Fatal("no visible focus style for buttons")
	}
	tagOf := map[string]string{}
	for _, m := range regexp.MustCompile(`<(\w+)\b[^>]*\bid="([^"]+)"`).FindAllStringSubmatch(studioMarkup, -1) {
		tagOf[m[2]] = m[1]
	}
	for _, m := range a11yClickRe.FindAllStringSubmatch(studioScript, -1) {
		switch tagOf[m[1]] {
		case "button", "input", "textarea", "select":
		default:
			t.Fatalf("#%s gets %s but is a <%s>, not reachable with Tab", m[1], m[2], tagOf[m[1]])
		}
	}
	created := map[string]string{}
	for _, m := range a11yCreateRe.FindAllStringSubmatch(studioScript, -1) {
		created[m[1]] = m[2]
	}
	for _, m := range a11yVarClick.FindAllStringSubmatch(studioScript, -1) {
		if tag := created[m[1]]; tag != "button" && tag != "input" {
			t.Fatalf("script element %s gets onclick but is not created as a button", m[1])
		}
	}
	if strings.Count(studioMarkup, "<a ") > 0 || strings.Contains(studioHTML, "contenteditable") {
		t.Fatal("new links or editable regions need their own keyboard review")
	}
}

// 页面不连任何外部地址：HTML 里没有外链，CSP 只许本机。
func TestStudioNoExternalURLs(t *testing.T) {
	lower := strings.ToLower(studioHTML)
	for _, bad := range []string{"http://", "https://", "ws://", "wss://", "@import", "<link", "<iframe", "<img", " src=", "src=\"//", "href=\"//"} {
		if strings.Contains(lower, bad) {
			t.Fatalf("studio page contains %q: it must work offline and never call out", bad)
		}
	}
	// CSS 的 url( 会拉取资源；脚本里的 URL.createObjectURL( 只在本机生成下载，不算。
	if style := studioMarkup[:strings.Index(studioMarkup, "</style>")]; strings.Contains(strings.ToLower(style), "url(") {
		t.Fatal("studio CSS loads a resource with url()")
	}
	// fetch 只许相对本机路径。
	for _, m := range regexp.MustCompile(`fetch\(\s*(['"\x60])([^'"\x60]*)`).FindAllStringSubmatch(studioScript, -1) {
		if !strings.HasPrefix(m[2], "/") || strings.HasPrefix(m[2], "//") {
			t.Fatalf("fetch target %q is not a same-origin path", m[2])
		}
	}
	rec := httptest.NewRecorder()
	writeStudioSecurityHeaders(rec)
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "connect-src 'self'") {
		t.Fatalf("CSP must pin default-src and connect-src to self: %q", csp)
	}
	allowed := map[string]bool{"'self'": true, "'none'": true, "'unsafe-inline'": true}
	for _, dir := range strings.Split(csp, ";") {
		f := strings.Fields(dir)
		for _, s := range f[min(1, len(f)):] {
			if !allowed[s] {
				t.Fatalf("CSP source %q in %q allows a non-local origin", s, dir)
			}
		}
	}
}
