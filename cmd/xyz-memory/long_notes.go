package main

import (
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// A long file is kept as many entries, cut where the person made a break. Kept
// whole, a diary of a year would match every search and would go to an AI whole.
const (
	splitOver = 3000 // characters; a shorter file stays one entry
	partAim   = 1500 // a part is closed at the next break once it is this long
	partMin   = 300  // a heading starts a new part once the current one is this long
	partMax   = 3000 // a paragraph longer than this is cut at the end of a sentence
)

func noteRows(source, srcSHA, filename, text string) []record {
	if utf8.RuneCountInString(text) <= splitOver {
		return []record{makeRecord(source, srcSHA, "file:"+filename, "note", text)}
	}
	var rows []record
	title := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	for _, part := range splitText(text) {
		// The position has no number in it: after an edit, the parts that did not
		// change are the same entries as before.
		rows = append(rows, withMeta(makeRecord(source, srcSHA, "part:"+filename, "note", part), time.Time{}, title, ""))
	}
	return rows
}

// splitText cuts at blank lines and before headings. Joined with blank lines the
// parts give the text back, apart from the number of blank lines.
func splitText(text string) []string {
	var parts []string
	var cur strings.Builder
	n := 0
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			parts = append(parts, s)
		}
		cur.Reset()
		n = 0
	}
	for _, para := range paragraphs(text) {
		size := utf8.RuneCountInString(para)
		if n > 0 && (n+size > partMax || n >= partAim || (n >= partMin && strings.HasPrefix(para, "#"))) {
			flush()
		}
		if n > 0 {
			cur.WriteString("\n\n")
		}
		cur.WriteString(para)
		n += size
	}
	flush()
	return parts
}

// paragraphs splits at blank lines; one longer than partMax is cut further, at
// line ends or sentence ends where there are any.
func paragraphs(text string) []string {
	var out []string
	var cur []string
	flush := func() {
		if p := strings.TrimSpace(strings.Join(cur, "\n")); p != "" {
			out = append(out, cutLong([]rune(p))...)
		}
		cur = cur[:0]
	}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return out
}

func cutLong(p []rune) []string {
	var out []string
	for len(p) > partMax {
		at := partMax
		for i := partMax; i > partMax/2; i-- {
			if strings.ContainsRune("\n。！？!?；;", p[i-1]) || (p[i-1] == '.' && p[i] == ' ') {
				at = i
				break
			}
		}
		out = append(out, strings.TrimSpace(string(p[:at])))
		p = p[at:]
	}
	return append(out, strings.TrimSpace(string(p)))
}
