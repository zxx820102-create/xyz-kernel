package main

import (
	"strings"
	"testing"
	"unicode"
)

func hanCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}

// 页面只放一个写入框（note）：首星不再自带第二个输入框，也不自己发 /api/import。
func TestStudioFirstStarReusesNoteBoxNoSecondInput(t *testing.T) {
	html := studioHTML
	for _, bad := range []string{"xyzWelcomeInput", "xyzWelcomeModal", "xyzLightStar", "first-star.md"} {
		if strings.Contains(html, bad) {
			t.Fatalf("second write box leftovers: %q", bad)
		}
	}
	if strings.Count(html, "id=\"note\"") != 1 {
		t.Fatalf("want exactly one note box, got %d", strings.Count(html, "id=\"note\""))
	}
	if strings.Contains(studioTrustWelcomeHTML, "<textarea") || strings.Contains(studioTrustWelcomeHTML, "<input") {
		t.Fatalf("overlay must not add a write box")
	}
	if strings.Contains(studioTrustWelcomeHTML, "/api/import") || strings.Contains(studioTrustWelcomeHTML, "dispatchEvent") {
		t.Fatalf("overlay must not write or fake events")
	}
	// 空库时在 note 框旁给示例句，点它只是填进 note 框，存仍走「存到这台电脑里」（by_hand）。
	if !strings.Contains(studioScript, "sampleText") || !strings.Contains(studioScript, "sampleBtn") {
		t.Fatalf("empty-vault sample button missing")
	}
}

// 浮层文字全部走多语词典：浮层本身不能写死汉字，词典里 zh 与 en 都要有这些键。
func TestStudioTrustOverlayTextIsInDictionary(t *testing.T) {
	if n := hanCount(studioTrustWelcomeHTML); n != 0 {
		t.Fatalf("overlay has %d hard-coded Han characters; move them into I18N", n)
	}
	zhStart := strings.Index(studioScriptI18N, "zh: {")
	enStart := strings.Index(studioScriptI18N, "en: {")
	if zhStart < 0 || enStart < zhStart {
		t.Fatalf("cannot locate dictionaries")
	}
	zh, en := studioScriptI18N[zhStart:enStart], studioScriptI18N[enStart:]
	for _, k := range []string{"sampleBtn", "sampleText", "trustBtn", "trustTitle", "trustClose", "trustRecheck", "trustChecking",
		"trustOK", "trustFail", "trustNoRead", "trustLocal", "trustNotLocal", "trustMcpNote", "trustCipher", "trustVols",
		"trustRecs", "trustRecsUnknown", "trustStatsErr", "trustRecsConflict", "trustAt", "trustErr"} {
		if !strings.Contains(zh, "    "+k+":") || !strings.Contains(en, "    "+k+":") {
			t.Fatalf("I18N key %q missing in zh or en", k)
		}
		if !strings.Contains(studioTrustWelcomeHTML, "t."+k) && !strings.Contains(studioTrustWelcomeHTML, "T()."+k) && k != "sampleBtn" && k != "sampleText" {
			t.Fatalf("overlay never uses T().%s", k)
		}
	}
}

// 说话只说做到的：不再出现「验签」「0 篡改」「不传云端」「30 秒」这类说过头的话；
// 页面要读接口给的 loopback_only / records 为空 / failed_files，不写死；打开页面不自动弹窗、不自动全量解密。
func TestStudioTrustOverlayClaimsMatchWhatItDoes(t *testing.T) {
	// 只查本 PR 的字：浮层本身＋词典里 trust*/sample* 那几行（页面别处如因果卡带的「验签」是另一个功能，不在此限）。
	var sb strings.Builder
	sb.WriteString(studioTrustWelcomeHTML)
	for _, ln := range strings.Split(studioScriptI18N, "\n") {
		if strings.Contains(ln, "    trust") || strings.Contains(ln, "    sample") {
			sb.WriteString(ln + "\n")
		}
	}
	all := sb.String()
	for _, bad := range []string{"验签", "篡改", "不传云端", "30秒", "30 秒", "1 秒见证", "立刻可搜", "30-second"} {
		if strings.Contains(all, bad) {
			t.Fatalf("overclaiming phrase still on the page: %q", bad)
		}
	}
	for _, need := range []string{"d.loopback_only", "d.records == null", "d.failed_files"} {
		if !strings.Contains(studioTrustWelcomeHTML, need) {
			t.Fatalf("overlay must read %s from the reply", need)
		}
	}
	if strings.Contains(studioTrustWelcomeHTML, "autoOpen") || strings.Contains(studioTrustWelcomeHTML, "runTrustCheck(true)") {
		t.Fatalf("overlay must not auto-open or auto-check on page load")
	}
}
