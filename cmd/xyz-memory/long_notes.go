package main

import (
	"crypto/sha256"
	"encoding/binary"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// A long file is kept as many entries, cut where the person made a break. Kept
// whole, a diary of a year would match every search and would go to an AI whole.
const (
	splitOver = 3000 // characters; a shorter file stays one entry
	partAim   = 1200 // how long a part is on average
	partMin   = 300  // no part ends before this, except the last one
	partMax   = 3000 // no part is longer, and a longer paragraph is cut
)

// typedNote is the file name that stands for no file: words typed in the memory
// room or after "remember".
const typedNote = "note.md"

func noteRows(source, srcSHA, filename, text string, seats []seatIndex) []record {
	whole := makeRecord(source, srcSHA, "file:"+filename, "note", text)
	title := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	if utf8.RuneCountInString(text) <= splitOver {
		if filename != typedNote {
			whole = withMeta(whole, time.Time{}, title, "")
		}
		return []record{whole}
	}
	var rows []record
	for _, part := range splitText(text) {
		// The position has no number in it: after an edit, the parts that did not
		// change are the same entries as before.
		r := withMeta(makeRecord(source, srcSHA, "part:"+filename, "note", part), time.Time{}, title, "")
		for _, m := range seats {
			m[r["id"]] = seat{whole: whole["id"]} // an older version kept, or was told to forget, the file as one
		}
		rows = append(rows, r)
	}
	return rows
}

// splitText cuts at blank lines and before headings. Joined with blank lines the
// parts give the text back, apart from the number of blank lines. Where it cuts
// depends on the paragraph at the cut, not on how much text came before, so
// something added at the top changes the parts around it and no others.
func splitText(text string) []string {
	var parts []string
	var cur strings.Builder
	n := 0
	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
		}
		cur.Reset()
		n = 0
	}
	for _, para := range paragraphs(text) {
		size := utf8.RuneCountInString(para)
		if n > 0 && (n+size > partMax || (n >= partMin && strings.HasPrefix(para, "#"))) {
			flush()
		}
		if n > 0 {
			cur.WriteString("\n\n")
		}
		cur.WriteString(para)
		n += size
		if n >= partMin && endsPart(para, size) {
			flush()
		}
	}
	flush()
	return parts
}

// endsPart picks the paragraphs a part may end with, by their own text: the
// longer one is, the likelier, which gives parts of partAim on average.
func endsPart(para string, size int) bool {
	sum := sha256.Sum256([]byte(para))
	return int(binary.BigEndian.Uint32(sum[:4])%partAim) < size
}

// paragraphs splits at blank lines; one longer than partMax is cut further, at
// line ends or sentence ends where there are any.
func paragraphs(text string) []string {
	var out []string
	var cur []string
	flush := func() {
		if len(cur) > 0 { // the spaces a line starts with stay: in code they mean something
			out = append(out, cutLong([]rune(strings.TrimRight(strings.Join(cur, "\n"), " \t\n")))...)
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
		out = append(out, string(p[:at]))
		p = p[at:]
	}
	return append(out, string(p))
}
