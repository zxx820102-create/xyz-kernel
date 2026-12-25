package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// searchLoc is the clock date windows and printed times use. Volume times are
// stored in UTC; people think in their own day.
var searchLoc = time.Local

var errSearchEmpty = errors.New("给点要搜的词、日期窗（--from/--to/--month）或 --around ID，再搜。 / Give search words, a date window (--from/--to/--month) or --around ID.")

type searchArgs struct {
	query, source, from, to, month, around string
	limit, context, k                      int
}

// parseSearch reads: search [WORDS...] [--key F --dir D] [--source S] [-n N] [-c CHARS]
// [--from D] [--to D] [--month M] [--around ID [-k N]] ; "--" ends the flags.
func parseSearch(args []string) (options, error) {
	o := options{command: "search"}
	sa := searchArgs{context: defaultContext}
	var words []string
	seenK := false
	for flags := true; len(args) > 0; args = args[1:] {
		arg := args[0]
		if !flags || !strings.HasPrefix(arg, "-") || arg == "-" {
			words = append(words, arg)
			continue
		}
		if arg == "--" {
			flags = false
			continue
		}
		if len(args) < 2 || args[1] == "" {
			return options{}, errUsage
		}
		if arg == "-k" {
			seenK = true
		}
		if err := setSearchFlag(&o, &sa, arg, args[1]); err != nil {
			return options{}, err
		}
		args = args[1:]
	}
	sa.query = strings.TrimSpace(strings.Join(words, " "))
	if err := checkSearchArgs(o, sa, seenK); err != nil {
		return options{}, err
	}
	o.sa = sa
	return o, nil
}

func searchNum(s string, min int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < min {
		return 0, errUsage
	}
	return n, nil
}

// setSearchFlag stores one "NAME VALUE" pair into o or sa; an unknown name or a bad number is a usage error.
func setSearchFlag(o *options, sa *searchArgs, arg, val string) (err error) {
	switch arg {
	case "--key":
		o.key = val
	case "--dir":
		o.dir = val
	case "--source":
		sa.source = val
	case "--from":
		sa.from = val
	case "--to":
		sa.to = val
	case "--month":
		sa.month = val
	case "--around":
		sa.around = val
	case "-n", "--limit":
		sa.limit, err = searchNum(val, 1)
	case "-c", "--context":
		sa.context, err = searchNum(val, 0)
	case "-k":
		sa.k, err = searchNum(val, 1)
	default:
		return errUsage
	}
	return err
}

// checkSearchArgs rejects flag combinations that cannot mean anything: half a key/dir pair, -k without
// --around, --around mixed with words/window/source, or nothing to search for at all.
func checkSearchArgs(o options, sa searchArgs, seenK bool) error {
	windowed := sa.from != "" || sa.to != "" || sa.month != ""
	if (o.key == "") != (o.dir == "") || (seenK && sa.around == "") {
		return errUsage
	}
	if sa.around != "" && (sa.query != "" || windowed || sa.source != "") {
		return errUsage
	}
	if sa.query == "" && !windowed && sa.around == "" {
		return errSearchEmpty
	}
	return nil
}

// termSafe makes text safe to print on a terminal: control characters and
// bidi overrides become spaces, so a stored memory cannot move the cursor,
// retitle the window or flip the reading order. Newlines survive only if asked.
func termSafe(s string, keepNL bool) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' && keepNL:
			return r
		case unicode.IsControl(r), r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
			return ' '
		}
		return r
	}, s)
}

func renderSnippet(spans []searchSpan, keepNL bool) string {
	var b strings.Builder
	for _, s := range spans {
		if s.H {
			b.WriteString("【" + termSafe(s.T, keepNL) + "】")
		} else {
			b.WriteString(termSafe(s.T, keepNL))
		}
	}
	return b.String()
}

// writeSearchMatch prints one hit: a header line, then its text indented.
func writeSearchMatch(b *strings.Builder, n int, m vaultSearchItem, oneLine bool) {
	mark := "  "
	if m.Self {
		mark = "▶ "
	}
	when := "时间不明 / time unknown"
	if t, err := time.Parse(time.RFC3339, m.Time); err == nil {
		when = t.In(searchLoc).Format("2006-01-02 15:04")
	}
	title := ""
	if m.Title != "" {
		title = " · 《" + termSafe(m.Title, false) + "》"
	}
	fmt.Fprintf(b, "%s[%d] %s · %s · %s%s · id:%s\n", mark, n, when, termSafe(m.Source, false), m.Role, title, m.ID[:12])
	body := renderSnippet(m.Snippet, oneLine)
	if oneLine {
		body = strings.ReplaceAll(strings.TrimRight(body, "\n"), "\n", "\n    ")
	}
	fmt.Fprintf(b, "    %s\n", body)
	if m.Later != "" {
		fmt.Fprintf(b, "    ↳ 后来改了，现在算数的是 / changed later, this is what counts now (id:%s): %s\n", m.Later[:shortIDLen], termSafe(m.LaterText, false))
	}
}

func execSearch(o options, out io.Writer) error {
	var newKey bool
	if o.dir == "" {
		var err error
		if o.key, o.dir, newKey, err = prepareStartPaths(""); err != nil {
			return err
		}
	}
	key, err := loadKey(o.key)
	if err != nil {
		return err
	}
	sa := o.sa
	lo, hi, err := parseDateWindow(sa.from, sa.to, sa.month, searchLoc, time.Now())
	if err != nil {
		return err
	}
	res, err := searchVaultContext(o.dir, key, searchOpts{Query: sa.query, Source: sa.source, Limit: min(sa.limit, 100), Context: sa.context, From: lo, To: hi, Around: sa.around, K: sa.k})
	if err != nil {
		return err
	}
	var b strings.Builder
	switch {
	case sa.around != "":
		b.WriteString("按库内顺序列出这条前后的记录（▶ 是它） / Records next to this one in vault order (▶ is it)\n")
	case len(res.Matches) == 0:
		b.WriteString("没有匹配 / No matches\n")
	default:
		fmt.Fprintf(&b, "匹配 %d 条，显示 %d 条 / %d matches, showing %d\n", res.Matched, len(res.Matches), res.Matched, len(res.Matches))
	}
	for i, m := range res.Matches {
		writeSearchMatch(&b, i+1, m, sa.context == 0)
	}
	if !lo.IsZero() || !hi.IsZero() {
		b.WriteString("日期：ChatGPT/Claude 导出的记录按它写下的时间算，其余按入库（卷封存）的时间算 / Dates: records from a ChatGPT or Claude export use when they were written; the rest use when they entered the vault\n")
	}
	if res.Undated > 0 {
		fmt.Fprintf(&b, "另有 %d 条旧记录没有时间，没列入日期窗 / %d older records have no time and were left out of the date window\n", res.Undated, res.Undated)
	}
	if newKey {
		b.WriteString(newKeyNotice(o.key))
	}
	if _, err = io.WriteString(out, b.String()); err == nil {
		warn(res.terminalNotice(vaultRef{key: o.key, dir: o.dir}))
	}
	return err
}
