package main

import (
	"strings"
	"testing"
)

// Studio must look at File.type (and the extension, since .amr/.silk/.m4a
// often arrive with an empty type) before reading a file as text.
func TestStudioUIBlocksMediaBeforeReading(t *testing.T) {
	fn := strings.Index(studioHTML, "async function importFile(f) {")
	if fn < 0 {
		t.Fatal("missing importFile")
	}
	body := studioHTML[fn:]
	body = body[:strings.Index(body, "\n}\n")]
	guard, read := strings.Index(body, "if (isMedia(f))"), strings.Index(body, "await f.text()")
	if guard < 0 || read < 0 || guard > read || !strings.Contains(body[guard:read], "T().notText") || !strings.Contains(body[guard:read], "return;") {
		t.Fatalf("guard must stop media before f.text(): %q", body)
	}
	for _, s := range []string{
		"/^(audio|image|video)\\//.test(f.type || '')",
		"wav|mp3|m4a|aac|amr|silk",
		"document.ondrop = e => { $('dropHint').hidden = true; if (!carriesFiles(e)) return; e.preventDefault(); showSettings(false, true); importFiles(e.dataTransfer.files); };",
		"$('file').onchange = e => { const picked = Array.from(e.target.files); e.target.value = ''; importFiles(picked); };",
		"if (r.status === 415) { $('msg').textContent = T().notText; return; }",
		"notText: '这像是一段音频、图片或视频，现在还存不了原声，先没有存。'",
		"notText: 'This looks like audio, an image or a video. Voice recordings cannot be stored yet, so nothing was saved.'",
	} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("missing %q", s)
		}
	}
	if strings.Count(studioHTML, "await f.text()") != 1 {
		t.Fatal("every file path must go through importFile")
	}
}

// Several files at once: each is imported and named; a Word file says what to
// do instead; old Chinese .txt files are read, not taken for audio.
func TestStudioTakesSeveralFilesAndOldEncodings(t *testing.T) {
	for _, s := range []string{
		`<input type="file" id="file" multiple hidden />`,
		"for (const f of files) {",
		"f.name + (lang === 'zh' ? '：' : ': ') + $('msg').textContent",
		`if (/\.(pdf|docx?|xlsx?|pptx?|pages|numbers|key)$/i.test(f.name || '')) { $('msg').textContent = T().notOffice; return; }`,
		"new TextDecoder(name, { fatal: true })",
		"'gb18030'",
		"count(/\\uFFFD/g) > count(/\\p{Script=Han}/gu)",
		"if (byHand) $('note').value = '';",
	} {
		if !strings.Contains(studioHTML, s) {
			t.Errorf("missing %q", s)
		}
	}
	for _, k := range []string{"importing", "emptyFile", "aiCfgCopied", "aiCfgManual", "notOffice", "empty", "aiCfgNext", "claudeCodeCopied"} {
		for _, lang := range []string{"zh", "en"} {
			i18nLine(t, lang, k)
		}
	}
}
