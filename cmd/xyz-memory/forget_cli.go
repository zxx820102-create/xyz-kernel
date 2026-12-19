package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const forgetWarning = "这条记忆会从本机删除，无法恢复"

// Accept a full ID only. A display prefix is not a stable deletion target.
func parseForget(args []string) (options, error) {
	o := options{command: "forget"}
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--yes" && !o.yes:
			o.yes = true
		case arg == "--verify-receipt" && !o.verifyReceipt:
			o.verifyReceipt = true
		case arg == "--no-receipt" && !o.noReceipt:
			o.noReceipt = true
		case arg == "--key" && o.key == "", arg == "--dir" && o.dir == "":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
				return options{}, errUsage
			}
			if arg == "--key" {
				o.key = args[0]
			} else {
				o.dir = args[0]
			}
			args = args[1:]
		case o.id == "" && digest.MatchString(arg):
			o.id = arg
		default:
			return options{}, errUsage
		}
	}
	return resolveForgetOptions(o)
}

func resolveForgetOptions(o options) (options, error) {
	if o.id == "" || (o.key == "") != (o.dir == "") || ((o.yes || o.noReceipt) && o.verifyReceipt) {
		return options{}, errUsage
	}
	if o.dir == "" {
		base, err := defaultMemoryDir()
		if err != nil {
			return options{}, err
		}
		o.key, o.dir = filepath.Join(base, "owner.key"), filepath.Join(base, "vault")
	}
	return o, nil
}

func runForget(o options, key [32]byte, out io.Writer) error {
	if o.verifyReceipt {
		match, err := verifyForgetReceipt(o.dir, key, o.id)
		if err != nil {
			return err
		}
		n := 0
		if match {
			n = 1
		}
		_, err = fmt.Fprintln(out, n)
		return err
	}
	if !o.yes {
		snap, err := defaultVaultCache.snapshot(o.dir, key)
		if err != nil {
			return err
		}
		if r := snap.byID[o.id]; r != nil {
			_, err = fmt.Fprintf(out, "id=%s source=%s role=%s\n%s\n", o.id, r["source"], r["role"], forgetWarning)
			return err
		}
		_, err = fmt.Fprintln(out, 0)
		return err
	}
	n, err := forgetRecord(o.dir, key, o.id, o.forgetOptions)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, n)
	return err
}
