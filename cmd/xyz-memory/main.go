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
	errUnknown = errors.New("no record with this ID")
)

const usageText = `usage: xyz-memory COMMAND [options]
  most commands also need --key FILE; start, forget, remember and mcp can use the default vault without it
  help [COMMAND], COMMAND --help  print this help, or the usage of one command
  --version, version             print build version and module without opening a vault
  init-key                       create a new 32-byte random key
  import --out NEW.xyze          seal xyz.memory.v1 from piped stdin
  verify --in FILE.xyze          validate and print only the count
  list --in FILE.xyze            IDs only, terminal required
  show --in FILE.xyze --id ID    reveal one entry on a trusted terminal
  find --in FILE.xyze            read a search term at the terminal, list matches
  merge --in A.xyze --with B.xyze --out NEW.xyze   combine under the same key
  drop --in FILE.xyze --id ID --out NEW.xyze   copy all other entries, original retained
  forget ID [--yes [--no-receipt] | --verify-receipt] [--key FILE --dir DIR]
  remember TEXT [--key FILE --dir DIR]   save one note like the Studio note box (alias: add; TEXT - reads stdin)
  import-dir --dir DIR           auto-shard xyz.memory.v1 from piped stdin into vol-*.xyze
  import-folder --dir DIR --from SRC --source TAG   batch-import local folder into vol-*.xyze
  stats-dir --dir DIR            print total volumes and records across vol-*.xyze
  scan-garbled --dir DIR         list IDs of records that look like binary read as text (read-only)
  studio --dir DIR               start loopback-only Local Sovereign Memory Studio
  start [--no-open]              zero-flag quickstart (auto-creates local key & vault, opens Studio)
  install-launcher --beta        put a double-click launcher on the macOS desktop (beta; prints no token)
  key-split                      split 32-byte key into 3 offline 2-of-3 recovery shares (TTY only)
  key-recover --s1 A --s2 B [--dir DIR]   rebuild the key from any 2 shares into a new --key file, only after it opens the vault
  mcp [--key FILE --dir DIR] [--cosmos FILE.xyz]   run MCP stdio server (read-only; what the AI reads goes to its AI service; XYZ_MCP_ALLOW_FORGET=1 only lets the AI hand you delete steps)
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
	if (!known && cmd != "forget" && cmd != "remember" && cmd != "help" && cmd != "install-launcher") || strings.HasPrefix(cmd, "-") {
		return ""
	}
	var lines []string
	for _, line := range strings.Split(usageText, "\n")[1:] {
		if strings.HasPrefix(line, "  "+cmd+" ") {
			lines = append(lines, "usage: xyz-memory "+strings.TrimSpace(line))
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
	noOpen, yes, verifyReceipt                                                       bool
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

func parse(args []string) (options, error) {
	if o, handled, err := parseSubcommand(args); handled {
		return o, err
	}
	args, noOpen := stripStartNoOpen(args)
	if len(args) == 0 || len(args)%2 != 1 {
		return options{}, errUsage
	}
	required, ok := commandFlags[args[0]]
	if !ok {
		return options{}, errUsage
	}
	required, ok = flagsForArity(args, required)
	if !ok {
		return options{}, errUsage
	}
	flags, ok := parseFlagPairs(args, required)
	if !ok {
		return options{}, errUsage
	}
	o := options{command: args[0], key: flags["--key"], in: flags["--in"], out: flags["--out"], id: flags["--id"], with: flags["--with"], dir: flags["--dir"], listen: flags["--listen"], from: flags["--from"], source: flags["--source"], s1: flags["--s1"], s2: flags["--s2"], cosmos: flags["--cosmos"], noOpen: noOpen}
	if !optionsValid(o) {
		return options{}, errUsage
	}
	return o, nil
}

// parseSubcommand handles the commands that own their flag grammar. handled=false means the
// generic key/value grammar applies.
func parseSubcommand(args []string) (options, bool, error) {
	if len(args) == 0 {
		return options{}, false, nil
	}
	switch args[0] {
	case "forget":
		o, err := parseForget(args[1:])
		return o, true, err
	case "remember", "add":
		o, err := parseRemember(args[1:])
		return o, true, err
	case "install-launcher":
		o, err := parseInstallLauncher(args)
		return o, true, err
	}
	return options{}, false, nil
}

func parseInstallLauncher(args []string) (options, error) {
	if len(args) == 1 {
		return options{}, errLauncherBeta
	}
	if len(args) != 2 || args[1] != "--beta" {
		return options{}, errUsage
	}
	return options{command: "install-launcher"}, nil
}

// flagsForArity picks the allowed flag set for args from the argument count: commands with an
// optional trailing flag take one extra pair, and mcp has three shapes. ok=false is a usage error.
func flagsForArity(args, required []string) ([]string, bool) {
	cmd := args[0]
	maxLen := 1 + 2*len(required)
	extra := len(args) == maxLen+2
	switch {
	case (cmd == "studio" || cmd == "start") && extra:
		return append(append([]string(nil), required...), "--listen"), true
	case cmd == "key-recover" && extra:
		return append(append([]string(nil), required...), "--dir"), true
	case cmd == "mcp" && len(args) == 1:
		return nil, true
	case cmd == "mcp" && len(args) == 3 && args[1] == "--cosmos":
		return []string{"--cosmos"}, true
	case cmd == "mcp" && extra:
		return []string{"--key", "--dir", "--cosmos"}, true
	case len(args) != maxLen:
		return nil, false
	}
	return required, true
}

// parseFlagPairs reads "--name value" pairs: every name must be allowed, values non-empty, no repeats.
func parseFlagPairs(args, allowed []string) (map[string]string, bool) {
	flags := make(map[string]string)
	for i := 1; i < len(args); i += 2 {
		name, value := args[i], args[i+1]
		if !slices.Contains(allowed, name) || value == "" || flags[name] != "" {
			return nil, false
		}
		flags[name] = value
	}
	return flags, true
}

// optionsValid checks the shape of --id, --cosmos and the .xyze paths.
func optionsValid(o options) bool {
	if o.id != "" && !digest.MatchString(o.id) {
		return false
	}
	if o.cosmos != "" && filepath.Ext(o.cosmos) != ".xyz" {
		return false
	}
	for _, path := range []string{o.in, o.out, o.with} {
		if path != "" && filepath.Ext(path) != ".xyze" {
			return false
		}
	}
	return true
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
		i := slices.IndexFunc(rows, func(r record) bool { return r["id"] == o.id })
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
	if o.listen == "" && tryReuseRunningStudio(vd, out, autoOpen) {
		return nil
	}
	return serveStudio(vd, k, o.listen, out, autoOpen)
}

func runWithKey(o options, key [32]byte, stdin io.Reader, out io.Writer) error {
	switch o.command {
	case "forget":
		return runForget(o, key, out)
	case "key-split":
		return runKeySplit(key, out)
	case "import-dir":
		return runImportDir(o.dir, key, stdin, out)
	case "import-folder":
		return importFolderToDir(o.dir, o.from, o.source, key, out)
	case "stats-dir":
		return runStatsDir(o.dir, key, out)
	case "scan-garbled":
		return runScanGarbled(o.dir, key, out)
	case "studio":
		return serveStudio(o.dir, key, o.listen, out, false)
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
		return runKeyRecover(o)
	}
	if o.command == "remember" {
		return runRemember(o, stdin, out)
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
