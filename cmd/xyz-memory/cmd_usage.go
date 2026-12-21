package main

// 命令参数写错时，只打这个命令自己的用法，再加一句错在哪；不打整页帮助（反例 K01）。
// 不认识的命令、没写命令，仍打整页帮助：那时人需要看有哪些命令。

import (
	"slices"
	"strings"
)

// usageErr 仍然 errors.Is(err, errUsage)，所以原来判断用法错误的地方都照旧。
type usageErr struct{ msg string }

func (e *usageErr) Error() string        { return e.msg }
func (e *usageErr) Is(target error) bool { return target == errUsage }

// cmdUsage 返回「一句错在哪」加 cmd 自己的用法；没有这个命令的用法时退回整页帮助。
func cmdUsage(cmd, zh, en string) error {
	help := commandHelp(cmd)
	if help == "" {
		return errUsage
	}
	return &usageErr{zh + " / " + en + "\n" + help}
}

func parse(args []string) (options, error) {
	o, err := parseArgs(args)
	if err == errUsage && len(args) > 0 {
		zh, en := diagnoseUsage(args)
		return o, cmdUsage(args[0], zh, en)
	}
	return o, err
}

// 各命令认得的选项（只用来说清错在哪，真正的解析在各自的 parse 里）。
var extraFlags = map[string][]string{
	"studio":      {"--listen", "--port"},
	"start":       {"--listen", "--port", "--no-open"},
	"key-recover": {"--dir"},
	"mcp":         {"--key", "--dir", "--cosmos"},
	"forget":      {"--yes", "--verify-receipt", "--no-receipt", "--key", "--dir"},
	"remember":    {"--key", "--dir", "--"},
	"search":      {"--key", "--dir", "--source", "--from", "--to", "--month", "--around", "--limit", "--context", "-n", "-c", "-k", "--"},
}

func diagnoseUsage(args []string) (zh, en string) {
	cmd, rest := args[0], args[1:]
	allowed := append(slices.Clone(commandFlags[cmd]), extraFlags[cmd]...)
	for i, a := range rest {
		switch {
		case strings.HasPrefix(a, "-") && len(a) > 1 && a != "--" && !slices.Contains(allowed, a) && (cmd != "search" || strings.HasPrefix(a, "--")):
			return "不认识的选项 " + a + "，什么都没做。", "Unknown option " + a + "; nothing was done."
		case i == len(rest)-1 && slices.Contains(commandFlags[cmd], a):
			return a + " 后面要跟一个值，什么都没做。", a + " needs a value; nothing was done."
		}
	}
	if i := slices.Index(rest, "--id"); i >= 0 && i+1 < len(rest) && !digest.MatchString(rest[i+1]) {
		if cmd == "drop" {
			return "drop 的 --id 要写完整的 64 位 ID，短 ID 不行；什么都没删。", "drop needs the full 64-character --id, not a short one; nothing was dropped."
		}
		return "--id 要写 8 到 64 位的 ID（search 里 id: 后面那串）。", "--id must be 8 to 64 hex characters (the id: shown by search)."
	}
	if _, fixed := commandFlags[cmd]; fixed && cmd != "mcp" {
		for _, f := range commandFlags[cmd] {
			if !slices.Contains(rest, f) {
				return "缺少 " + f + "，什么都没做。", "Missing " + f + "; nothing was done."
			}
		}
	}
	return "参数的个数或写法不对，什么都没做。", "The arguments are wrong; nothing was done."
}
