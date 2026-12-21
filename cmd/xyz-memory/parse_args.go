package main

// 命令行参数解析（从 main.go 原样挪出，行为不变；main.go 超过自检文件大小门槛）。

import (
	"path/filepath"
	"slices"
)

// parseArgs 是通用的 --选项 值 语法；对外的 parse 在 cmd_usage.go，把用法错误收窄到这个命令。
func parseArgs(args []string) (options, error) {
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
	if p := flags["--port"]; p != "" {
		addr, err := portListen(p)
		if err != nil {
			return options{}, err
		}
		o.listen, o.fixedPort = addr, true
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
	case "search":
		o, err := parseSearch(args[1:])
		return o, true, err
	case "remember", "add":
		o, err := parseRemember(args[1:])
		return o, true, err
	case "install-launcher":
		o, err := parseInstallLauncher(args)
		return o, true, err
	case "compact":
		o, err := parseCompact(args[1:])
		return o, true, err
	case "suitcase":
		o, err := parseSuitcase(args[1:])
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
		return append(append([]string(nil), required...), "--listen", "--port"), true
	case cmd == "key-recover" && extra:
		return append(append([]string(nil), required...), "--dir"), true
	case cmd == "import-folder" && len(args) == maxLen-2:
		// --source is optional: the content says where it came from.
		return required[:len(required)-1], true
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
	if o.id != "" && !(digest.MatchString(o.id) || (o.command == "show" && isIDRef(o.id))) {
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
