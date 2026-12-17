package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// cssRule returns the declaration block of the rule whose selector is exactly sel.
func cssRule(t *testing.T, sel string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)(?:^|[\s;}])` + regexp.QuoteMeta(sel) + `\s*\{([^}]*)\}`)
	m := re.FindStringSubmatch(warmHumanAppHTML)
	if m == nil {
		t.Fatalf("CSS rule %q not found in embedded HTML", sel)
	}
	return m[1]
}

func cssVar(t *testing.T, name string) [3]float64 {
	t.Helper()
	re := regexp.MustCompile(`--` + regexp.QuoteMeta(name) + `:\s*#([0-9a-fA-F]{6})`)
	m := re.FindStringSubmatch(warmHumanAppHTML)
	if m == nil {
		t.Fatalf("CSS variable --%s not found", name)
	}
	return hexRGB(t, m[1])
}

func hexRGB(t *testing.T, h string) [3]float64 {
	t.Helper()
	var c [3]float64
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		c[i] = float64(v)
	}
	return c
}

func relLum(c [3]float64) float64 {
	var l [3]float64
	for i, v := range c {
		v /= 255
		if v <= 0.03928 {
			l[i] = v / 12.92
		} else {
			l[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

func contrastRatio(a, b [3]float64) float64 {
	la, lb := relLum(a), relLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func declColor(t *testing.T, rule, prop string) [3]float64 {
	t.Helper()
	m := regexp.MustCompile(`(?:^|[\s;])` + prop + `:\s*#([0-9a-fA-F]{6})`).FindStringSubmatch(rule)
	if m == nil {
		t.Fatalf("no %s hex colour in rule %q", prop, rule)
	}
	return hexRGB(t, m[1])
}

func TestWarmUXViewportAndOverflowRules(t *testing.T) {
	for _, want := range []string{
		`<meta name="viewport" content="width=device-width,initial-scale=1" />`,
		"max-width:100%",
		"overflow-wrap:anywhere",
		"@media (max-width:420px)",
		"-webkit-text-size-adjust:100%",
	} {
		if !strings.Contains(warmHumanAppHTML, want) {
			t.Errorf("embedded HTML lacks %q", want)
		}
	}
	// Containers that hold long user text must be allowed to shrink inside a 390px screen.
	for _, sel := range []string{".card", ".item", ".warmth"} {
		if r := cssRule(t, sel); !strings.Contains(r, "max-width:100%") {
			t.Errorf("%s must carry max-width:100%%, got %q", sel, r)
		}
	}
	if r := cssRule(t, "body"); !strings.Contains(r, "overflow-wrap:anywhere") || !strings.Contains(r, "max-width:100%") {
		t.Errorf("body must wrap long words and stay within the viewport, got %q", r)
	}
	if r := cssRule(t, "textarea, input[type=text], input[type=number]"); !strings.Contains(r, "min-width:0") {
		t.Errorf("form fields need min-width:0 so flex rows can shrink, got %q", r)
	}
	// No fixed inline width may exceed the screen: every inline width must be capped.
	for _, m := range regexp.MustCompile(`style="[^"]*width:\d+px[^"]*"`).FindAllString(warmHumanAppHTML, -1) {
		if !strings.Contains(m, "max-width:100%") {
			t.Errorf("inline fixed width without max-width:100%%: %s", m)
		}
	}
}

func TestWarmUXTapTargetsAtLeast44px(t *testing.T) {
	for _, sel := range []string{".tab", "button.primary", "button.soft", ".link-btn", ".check", "textarea, input[type=text], input[type=number]"} {
		if r := cssRule(t, sel); !strings.Contains(r, "min-height:44px") {
			t.Errorf("%s must declare min-height:44px, got %q", sel, r)
		}
	}
	r := cssRule(t, ".check input")
	if !strings.Contains(r, "width:20px") || !strings.Contains(r, "height:20px") {
		t.Errorf("checkbox must be 20x20, got %q", r)
	}
	if strings.Contains(warmHumanAppHTML, `<label style=`) {
		t.Error("the burn-after-read label must use .check, not a tiny inline style")
	}
}

func TestWarmUXContrastAtLeast4_5(t *testing.T) {
	white := [3]float64{255, 255, 255}
	gold, card := cssVar(t, "gold"), cssVar(t, "card")
	sage, sageSoft := cssVar(t, "sage"), cssVar(t, "sage-soft")
	muted, goldSoft, bg := cssVar(t, "muted"), cssVar(t, "gold-soft"), cssVar(t, "bg")
	ink := cssVar(t, "ink")
	checks := []struct {
		name string
		a, b [3]float64
	}{
		{"white text on gold (.tab.active, button.primary)", white, gold},
		{"gold text on card (.link-btn)", gold, card},
		{"sage on sage-soft (button.soft, .badge)", sage, sageSoft},
		{"muted on card (.tab, .meta)", muted, card},
		{"muted on page bg (.check, .meta)", muted, bg},
		{"warmth text on gold-soft (.warmth)", declColor(t, cssRule(t, ".warmth"), "color"), goldSoft},
		{"ink on page bg", ink, bg},
	}
	for _, c := range checks {
		if r := contrastRatio(c.a, c.b); r < 4.5 {
			t.Errorf("%s: contrast %.2f:1 < 4.5:1", c.name, r)
		} else {
			t.Logf("%s: %.2f:1", c.name, r)
		}
	}
	if !strings.Contains(warmHumanAppHTML, "--gold:#9a6414;") {
		t.Error("--gold must be the darker #9a6414")
	}
	low := strings.ToLower(warmHumanAppHTML)
	if strings.Contains(low, "#c7892b") || strings.Contains(low, "199,137,43") {
		t.Error("the old low-contrast gold #c7892b must be gone from the page")
	}
}

func warmState(t *testing.T, h http.Handler) map[string]any {
	t.Helper()
	var st map[string]any
	if err := json.Unmarshal([]byte(warmRequest(t, h, http.MethodGet, "/api/state", "", http.StatusOK)), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestWarmHON1WarmthIsHonestWithZeroRealHelps(t *testing.T) {
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st := warmState(t, h)
	text, _ := st["warmth_text"].(string)
	if !strings.Contains(text, "还没有真实互助") || strings.Contains(text, "100") || strings.Contains(text, "温暖指数") {
		t.Fatalf("0 confirmed helps must say so plainly and show no index, got %q", text)
	}
	if n, _ := st["confirmed_helps"].(float64); n != 0 {
		t.Fatalf("confirmed_helps = %v, want 0", st["confirmed_helps"])
	}
	// The page must print the server sentence, never rebuild "温暖指数 100.00" itself.
	if !strings.Contains(warmHumanAppHTML, "d.warmth_text") || strings.Contains(warmHumanAppHTML, "love_index.toFixed") {
		t.Error("page must render d.warmth_text and not format love_index on its own")
	}

	w, token := localWish(t, h)
	warmRequest(t, h, http.MethodPost, "/api/offer", `{"wish_id":"`+w.ID+`","helper":"朋友","message":"我来帮"}`, http.StatusOK)
	if text, _ := warmState(t, h)["warmth_text"].(string); strings.Contains(text, "温暖指数") {
		t.Fatalf("an unconfirmed offer is not a real help yet, got %q", text)
	}
	// 同一台机自己确认：能完成，但页头仍是“还没有真实互助”。真实互助的页头见 TestA2TwoNodeRealHelpReplyAndCredits。
	localPost(t, h, "/api/confirm", token, map[string]string{"wish_id": w.ID, "gratitude": "谢谢你"}, http.StatusOK)
	st = warmState(t, h)
	if text, _ = st["warmth_text"].(string); !strings.Contains(text, "还没有真实互助") {
		t.Fatalf("self-confirmed help must not count, got %q", text)
	}
}

func TestWarmHON1CreditsSameSourceAsAPI(t *testing.T) {
	if strings.Contains(warmHumanAppHTML, "可用积分：100") {
		t.Fatal("the page must not hard-code a balance; it showed 100 while /api/state said 70")
	}
	if !strings.Contains(warmHumanAppHTML, "d.my_credits_text") || strings.Contains(warmHumanAppHTML, "d.my_credits ||") {
		t.Fatal("page must print the server-formatted balance (d.my_credits_text)")
	}
	h, err := newWarmHumanAppHandler(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for step, body := range []string{"", `{"title":"同源测试悬赏","amount":12}`} {
		if body != "" {
			warmRequest(t, h, http.MethodPost, "/api/bounty/post", body, http.StatusOK)
		}
		st := warmState(t, h)
		bal, ok := st["my_credits"].(float64)
		if !ok {
			t.Fatalf("step %d: my_credits missing from /api/state", step)
		}
		want := fmt.Sprintf("我的可用积分：%.1f", bal)
		if got, _ := st["my_credits_text"].(string); got != want {
			t.Fatalf("step %d: my_credits_text = %q, want %q (my_credits=%v)", step, got, want, bal)
		}
	}
	// 100 start - 30 seeded escrow - 12 = 58
	if st := warmState(t, h); st["my_credits"].(float64) != 58 {
		t.Fatalf("expected 58 credits after seeded 30 and posted 12, got %v", st["my_credits"])
	}
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile("../../" + rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWarmHON1ReadmeBuildsBeforeApp(t *testing.T) {
	for _, rel := range []string{"README.md", "docs/CONTRIBUTE-BY-ROLE.md"} {
		doc := readRepoFile(t, rel)
		build, app := strings.Index(doc, "make build"), strings.Index(doc, "./bin/xyz-hyper app")
		if build < 0 || app < 0 || build > app {
			t.Errorf("%s: `make build` (at %d) must come before `./bin/xyz-hyper app` (at %d)", rel, build, app)
		}
	}
	// Inside the Quickstart code block, no ./bin/xyz-hyper command may precede `make build`.
	readme := readRepoFile(t, "README.md")
	block := readme[strings.Index(readme, "```bash"):]
	if first := strings.Index(block, "./bin/xyz-hyper "); first < strings.Index(block, "make build") {
		t.Error("README quickstart: a ./bin/xyz-hyper command precedes `make build`")
	}
}
