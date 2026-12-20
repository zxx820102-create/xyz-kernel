package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

var (
	errRememberEmpty = errors.New("没有要记的字，什么都没记下。用法：xyz-memory remember \"一句话\" / Nothing to save. Usage: xyz-memory remember \"some text\"")
	// 候选措辞，待 Zack 定。
	errRememberForgotten = errors.New("这段之前用 forget 删过，按删除回执没有再记。 / This was forgotten before; per the deletion receipt it was not saved again.")
	errRememberSize      = errors.New("这段字太长或读不出来，没有记下（一条最多 512 KiB）。 / The text is too long or unreadable; nothing was saved (512 KiB per note at most).")
)

// parseRemember reads: remember [--key FILE --dir DIR] [--] TEXT... ; TEXT "-" reads stdin.
func parseRemember(args []string) (options, error) {
	o := options{command: "remember"}
	var words []string
	for flags := true; len(args) > 0; args = args[1:] {
		arg := args[0]
		switch {
		case flags && arg == "--":
			flags = false
		case flags && (arg == "--key" && o.key == "" || arg == "--dir" && o.dir == ""):
			if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "--") {
				return options{}, errUsage
			}
			if arg == "--key" {
				o.key = args[1]
			} else {
				o.dir = args[1]
			}
			args = args[1:]
		case flags && strings.HasPrefix(arg, "--"):
			return options{}, errUsage
		default:
			words = append(words, arg)
		}
	}
	if (o.key == "") != (o.dir == "") {
		return options{}, errUsage
	}
	o.text = strings.Join(words, " ")
	return o, nil
}

// runRemember saves one note with the same two steps as the Studio note box:
// parseDirectInput("text", "note.md", …) and then ingestRecordsToDir.
func runRemember(o options, stdin io.Reader, out io.Writer) error {
	raw := []byte(o.text)
	if o.text == "-" {
		var err error
		if raw, err = io.ReadAll(io.LimitReader(stdin, maxText+1)); err != nil {
			return errRememberSize
		}
	}
	if strings.TrimSpace(string(raw)) == "" {
		return errRememberEmpty
	}
	if len(raw) > maxText {
		return errRememberSize
	}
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
	rows, err := parseDirectInput("text", "note.md", raw)
	if err != nil {
		return errRememberSize
	}
	added, _, _, err := ingestRecordsToDir(o.dir, key, rows, maxRecords)
	if err != nil {
		return err
	}
	// Only IDs forgotten by an older build are refused (see ingestRecordsToDir).
	if snap, serr := defaultVaultCache.snapshot(o.dir, key); added == 0 && serr == nil && snap.forgotten.has(rows[0]["id"]) && !snap.forgotten.covers(rows[0]["id"]) {
		return errRememberForgotten
	}
	if added == 0 {
		_, err = fmt.Fprintln(out, "这段已经记过，没有重复记。 / Already saved; nothing new was added.")
	} else {
		_, err = fmt.Fprintf(out, "已记下 %d 条，加密存在本机库里。 / Saved %d note to the local encrypted vault.\n", added, added)
	}
	for _, r := range rows {
		if err == nil {
			_, err = fmt.Fprintf(out, "id=%s\n", r["id"])
		}
	}
	if err == nil && newKey {
		_, err = fmt.Fprint(out, newKeyNotice(o.key))
	}
	return err
}
