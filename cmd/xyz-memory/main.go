// Command xyz-memory seals one bounded document into a local XYZE capsule.
// It never sends data to a model or records a history. Its only network
// listener is the loopback-only Studio started by `studio` or `start`, bound to 127.0.0.1.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

var (
	errUsage   = errors.New(usageText)
	errTTY     = errors.New("private display requires a terminal")
	errUnknown = errors.New("库里没有这个 ID，什么都没做。 / No record with this ID; nothing was done.")
)

const usageText = `usage: xyz-memory COMMAND [options]
  第一次来：运行 xyz-memory start 打开记忆室，备份也在里面点 / new here: run xyz-memory start, which opens your memory room; backups are made there too
  most commands also need --key FILE; start, forget, remember and mcp can use the default vault without it
  help [COMMAND], COMMAND --help  print this help, or the usage of one command
  --version, version             print build version and module without opening a vault
  init-key                       create a new 32-byte random key
  import --out NEW.xyze          seal xyz.memory.v1 from piped stdin
  verify --in FILE.xyze          validate and print only the count
  list --in FILE.xyze            IDs only, terminal required
  show --in FILE.xyze --id ID    reveal one entry on a trusted terminal (ID: full, or the first 8+ characters if only one matches)
  find --in FILE.xyze            read a search term at the terminal, list matches
  merge --in A.xyze --with B.xyze --out NEW.xyze   combine under the same key
  drop --in FILE.xyze --id ID --out NEW.xyze   copy all other entries, original retained
  forget ID [--yes [--no-receipt] | --verify-receipt] [--key FILE --dir DIR]
                                 ID: the full ID, or the first 8+ characters search shows (id:...); if more than one matches, nothing is deleted and the candidates are listed
                                 --no-receipt keeps no receipt: an earlier copy of that volume put back later brings the entry back, with no warning
  search WORDS [--key FILE --dir DIR] [--source S] [-n N] [-c CHARS] [--from DATE] [--to DATE | --month YYYY-MM]
  search --around ID [-k N] [--key FILE --dir DIR]   list the records next to ID (full, or the first 8+ characters) in vault order; terminal only
  remember TEXT [--key FILE --dir DIR]   save one note like the Studio note box (alias: add; TEXT - reads stdin)
  import-dir --dir DIR           auto-shard xyz.memory.v1 from piped stdin into vol-*.xyze
  import-folder --dir DIR --from SRC [--source TAG]   batch-import local folder into vol-*.xyze (source is recognised from the content; TAG is optional)
  stats-dir --dir DIR            print total volumes and records across vol-*.xyze
  scan-garbled --dir DIR         list IDs of records that look like binary read as text (read-only)
  compact --dir DIR [--archive-dir DIR] [--apply]  merge vol-*.xyze (dry-run by default; --apply archives originals, never deletes; future forget does not modify archived copies)
  suitcase pack --dir DIR --out FILE.zip          pack verified volumes & forget receipts (never includes key)
  suitcase restore --in FILE.zip [--key FILE --dir DIR] [--s1 A --s2 B]  verify & restore into an empty dir (default vault without --key/--dir; --s1/--s2 also recovers key)
  studio --dir DIR               start loopback-only Local Sovereign Memory Studio
  start [--no-open] [--port N]   zero-flag quickstart (auto-creates local key & vault, opens Studio; --port picks the port)
  install-launcher --beta        put a double-click launcher on the macOS desktop (beta; prints no token)
  key-split                      split 32-byte key into 3 offline 2-of-3 recovery shares (TTY only)
  key-recover --s1 A --s2 B [--dir DIR]   rebuild the key from any 2 shares into a new --key file, only after it opens the vault
  mcp [--key FILE --dir DIR] [--cosmos FILE.xyz]   run MCP stdio server (the AI reads, and can hand you a sentence that you save in Studio; what it reads goes to its AI service; XYZ_MCP_ALLOW_FORGET=1 only lets the AI hand you delete steps)
xyz and xyz-memory are the same program: type xyz for short; if xyz runs something else on your machine, keep using xyz-memory (scripts and MCP configs use xyz-memory)`

// progName is the name shown in help and usage hints. main sets it from argv[0]:
// the same binary runs as xyz (short name) or xyz-memory (permanent name).
// --version, MCP serverInfo and on-disk names stay xyz-memory on purpose.
var progName = "xyz-memory"

// programName maps argv[0] to xyz or xyz-memory. macOS file systems are
// case-insensitive by default, so XYZ reaches us too; anything else keeps the long name.
func programName(argv0 string) string {
	base := strings.ToLower(argv0[strings.LastIndexAny(argv0, `/\`)+1:])
	if strings.TrimSuffix(base, ".exe") == "xyz" {
		return "xyz"
	}
	return "xyz-memory"
}

// branded rewrites usage hints to the name the user actually typed.
func branded(s string) string {
	if progName == "xyz-memory" {
		return s
	}
	return strings.NewReplacer("usage: xyz-memory ", "usage: "+progName+" ", "用法：xyz-memory ", "用法："+progName+" ", "Usage: xyz-memory ", "Usage: "+progName+" ").Replace(s)
}

// commandFlags lists the flags each fixed-arity command requires.
var commandFlags = map[string][]string{
	"--version":     {},
	"init-key":      {"--key"},
	"import":        {"--key", "--out"},
	"verify":        {"--key", "--in"},
	"list":          {"--key", "--in"},
	"find":          {"--key", "--in"},
	"merge":         {"--key", "--in", "--with", "--out"},
	"show":          {"--key", "--in", "--id"},
	"drop":          {"--key", "--in", "--id", "--out"},
	"import-dir":    {"--key", "--dir"},
	"import-folder": {"--key", "--dir", "--from", "--source"},
	"stats-dir":     {"--key", "--dir"},
	"scan-garbled":  {"--key", "--dir"},
	"compact":       {"--key", "--dir", "--archive-dir", "--apply"},
	"suitcase":      {"--key", "--dir", "--out", "--in", "--s1", "--s2"},
	"studio":        {"--key", "--dir"},
	"start":         {},
	"key-split":     {"--key"},
	"key-recover":   {"--key", "--s1", "--s2"},
	"mcp":           {"--key", "--dir"},
}

// helpFor answers help requests before any vault or key is touched.
// ok reports a help request; an empty text means the command is unknown.
func helpFor(args []string) (text string, ok bool) {
	switch {
	case len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h"):
		return usageText, true
	case len(args) == 2 && args[0] == "help":
		return commandHelp(args[1]), true
	case len(args) == 2 && (args[1] == "--help" || args[1] == "-h"):
		return commandHelp(args[0]), true
	}
	return "", false
}

func commandHelp(cmd string) string {
	switch cmd {
	case "add":
		cmd = "remember"
	case "version":
		cmd = "--version"
	}
	if cmd == "--version" {
		for _, line := range strings.Split(usageText, "\n") {
			if strings.HasPrefix(line, "  --version, version ") {
				return "usage: xyz-memory " + strings.TrimSpace(line)
			}
		}
	}
	needs, known := commandFlags[cmd]
	if (!known && cmd != "forget" && cmd != "remember" && cmd != "search" && cmd != "help" && cmd != "install-launcher") || strings.HasPrefix(cmd, "-") {
		return ""
	}
	var lines []string
	for _, line := range strings.Split(usageText, "\n")[1:] {
		if strings.HasPrefix(line, "  "+cmd+" ") {
			lines = append(lines, "usage: xyz-memory "+strings.TrimSpace(line))
		} else if cmd == "forget" && len(lines) >= 1 && strings.HasPrefix(line, "                 ") {
			lines = append(lines, "  "+strings.TrimSpace(line))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if slices.Contains(needs, "--key") && !strings.Contains(lines[0], "--key") {
		lines = append(lines, "  also needs --key FILE")
	}
	return strings.Join(lines, "\n")
}

type options struct {
	forgetOptions
	command, key, in, out, id, with, dir, listen, from, source, s1, s2, cosmos, text string
	noOpen, yes, verifyReceipt, fixedPort, outTTY                                    bool
	sa                                                                               searchArgs
}

func stripStartNoOpen(args []string) ([]string, bool) {
	if len(args) == 0 || args[0] != "start" {
		return args, false
	}
	filtered := make([]string, 0, len(args))
	var noOpen bool
	for _, a := range args {
		if a == "--no-open" && !noOpen {
			noOpen = true
			continue
		}
		filtered = append(filtered, a)
	}
	return filtered, noOpen
}

func collect(o options, key [32]byte, stdin io.Reader) ([]record, error) {
	var raw []byte
	var err error
	if o.command == "import" {
		raw, err = io.ReadAll(io.LimitReader(stdin, maxJSON+1))
		if err != nil {
			return nil, errFormat
		}
	} else {
		raw, err = openMemory(o.in, key)
		if err != nil {
			return nil, err
		}
	}
	rows, err := decode(raw)
	if err != nil {
		return nil, err
	}
	if o.command != "import" && o.command != "verify" {
		dirs := []string{filepath.Dir(o.in)}
		if o.command == "merge" {
			dirs = append(dirs, filepath.Dir(o.out))
		}
		rows = dropForgotten(key, rows, dirs...)
	}
	if o.command == "import" {
		if len(rows) == 0 {
			return nil, errFormat
		}
		if err := seal(o.out, key, raw); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func output(o options, rows []record, key [32]byte, out io.Writer) error {
	switch o.command {
	case "list":
		for _, r := range rows {
			if _, err := fmt.Fprintln(out, r["id"]); err != nil {
				return err
			}
		}
		return nil
	case "show", "drop":
		id := o.id
		if o.command == "show" { // show takes a short ID (exactly one match); drop stays full-ID only
			var err error
			if id, err = resolveIDPrefix(rowIDs(rows), o.id); err != nil {
				return err
			}
		}
		i := slices.IndexFunc(rows, func(r record) bool { return r["id"] == id })
		if i < 0 {
			return errUnknown
		}
		if o.command == "show" {
			// All labels are ASCII. Quote the text to neutralize terminal controls.
			r := rows[i]
			_, err := fmt.Fprintf(out, "id=%s source=%s source_sha256=%s role=%s text=%q\n", r["id"], r["source"], r["source_sha256"], r["role"], r["text"])
			return err
		}
		rows = append(rows[:i:i], rows[i+1:]...)
		raw, err := encodeRows(rows)
		if err != nil {
			return err
		}
		if err := seal(o.out, key, raw); err != nil {
			return err
		}

	}
	_, err := fmt.Fprintln(out, len(rows))
	return err
}

func runDefaultVault(o options, stdin io.Reader, out io.Writer, outTTY bool) error {
	kp, vd, newKey, err := prepareStartPaths("")
	if err != nil {
		return err
	}
	// mcp speaks JSON-RPC on stdout, so only start prints the notice.
	if newKey && o.command == "start" {
		if _, err := fmt.Fprint(out, newKeyNotice(kp)); err != nil {
			return err
		}
	}
	k, err := loadKey(kp)
	if err != nil {
		return err
	}
	if o.command == "mcp" {
		cosmosPath := o.cosmos
		if cosmosPath == "" {
			cosmosPath = discoverDefaultCosmos(vd)
		}
		return serveMCP(vd, k, cosmosPath, stdin, out)
	}
	autoOpen := shouldAutoOpen(outTTY, o.noOpen)
	if (o.listen == "" && tryReuseRunningStudio(vd, out, autoOpen)) || (o.fixedPort && tryReuseOnPort(vd, o.listen, out, autoOpen)) {
		return nil
	}
	if !launchMode() {
		fmt.Fprint(out, startKeepOpenNote())
	}
	return serveStudioAt(vd, k, o.listen, o.fixedPort, out, autoOpen)
}

func runWithKey(o options, key [32]byte, stdin io.Reader, out io.Writer) error {
	switch o.command {
	case "forget":
		return runForget(o, key, out)
	case "key-split":
		return runKeySplit(o.key, key, out)
	case "import-dir":
		return runImportDir(vaultRef{key: o.key, dir: o.dir}, key, stdin, out)
	case "import-folder":
		return importFolderToDir(vaultRef{key: o.key, dir: o.dir}, o.from, o.source, key, out)
	case "stats-dir":
		return runStatsDir(vaultRef{key: o.key, dir: o.dir}, key, out)
	case "scan-garbled":
		return runScanGarbled(o.dir, key, out)
	case "compact":
		return runCompactWithKey(o, key, out)
	case "studio":
		return serveStudioAt(o.dir, key, o.listen, o.fixedPort, out, false)
	case "mcp":
		return serveMCP(o.dir, key, o.cosmos, stdin, out)
	}
	rows, err := collect(o, key, stdin)
	if err != nil {
		return err
	}
	if o.command == "find" {
		return find(rows, stdin, out)
	}
	if o.command == "merge" {
		if rows, err = merge(o, key, rows); err != nil {
			return err
		}
	}
	return output(o, rows, key, out)
}

func run(args []string, stdin io.Reader, out io.Writer, inTTY, outTTY bool) error {
	if len(args) == 1 && args[0] == "version" {
		args = []string{"--version"}
	}
	if text, ok := helpFor(args); ok {
		if text == "" {
			return errUsage
		}
		_, err := fmt.Fprintln(out, branded(text))
		return err
	}
	o, err := parse(args)
	if err != nil {
		return err
	}
	o.outTTY = outTTY
	if o.command == "--version" {
		info, ok := debug.ReadBuildInfo()
		if !ok {
			return errors.New("build information unavailable")
		}
		_, err := fmt.Fprintf(out, "xyz-memory %s (%s)\n", info.Main.Version, info.Main.Path)
		return err
	}
	if (o.command == "find" && (!inTTY || !outTTY)) || ((o.command == "show" || o.command == "list" || o.command == "key-split") && !outTTY) {
		return errTTY
	}
	if o.command == "search" {
		if !outTTY {
			return errTTY
		}
		return execSearch(o, out)
	}
	if (o.command == "import" || o.command == "import-dir") && inTTY {
		return errUsage
	}
	if o.command == "install-launcher" {
		return runInstallLauncher(out)
	}
	if o.command == "init-key" {
		return initialize(o.key)
	}
	if o.command == "key-recover" {
		if err := runKeyRecover(o); err != nil {
			return err
		}
		_, err := io.WriteString(out, keyBackText(o.key))
		return err
	}
	if handled, err := runNoKeyCommand(o, stdin, out); handled {
		return err
	}
	if o.command == "start" || (o.command == "mcp" && o.key == "" && o.dir == "") {
		return runDefaultVault(o, stdin, out, outTTY)
	}
	key, err := loadKey(o.key)
	if err != nil {
		return err
	}
	return runWithKey(o, key, stdin, out)
}

func main() {
	progName = programName(os.Args[0])
	if err := run(os.Args[1:], os.Stdin, os.Stdout, terminal(os.Stdin), terminal(os.Stdout)); err != nil {
		fmt.Fprintln(os.Stderr, branded(err.Error()))
		os.Exit(1)
	}
}
