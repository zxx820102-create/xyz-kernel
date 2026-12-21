package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func parseSuitcase(args []string) (options, error) {
	if len(args) == 0 || (args[0] != "pack" && args[0] != "restore") {
		return options{}, errUsage
	}
	o := options{command: "suitcase", source: args[0]}
	for i := 1; i < len(args); i++ {
		if i+1 >= len(args) || args[i+1] == "" {
			return options{}, errUsage
		}
		switch args[i] {
		case "--key":
			i++
			o.key = args[i]
		case "--dir":
			i++
			o.dir = args[i]
		case "--out":
			i++
			o.out = args[i]
		case "--in":
			i++
			o.in = args[i]
		case "--s1":
			i++
			o.s1 = args[i]
		case "--s2":
			i++
			o.s2 = args[i]
		default:
			return options{}, errUsage
		}
	}
	if o.key == "" || o.dir == "" {
		return options{}, errUsage
	}
	if o.source == "pack" && (o.out == "" || o.s1 != "" || o.s2 != "") {
		return options{}, errUsage
	}
	if o.source == "restore" && (o.in == "" || (o.s1 == "") != (o.s2 == "")) {
		return options{}, errUsage
	}
	return o, nil
}

func runSuitcase(o options, out io.Writer) error {
	var (
		res suitcaseResult
		err error
	)
	if o.source == "pack" {
		key, kErr := loadKey(o.key)
		if kErr != nil {
			return kErr
		}
		res, err = packSuitcase(o.dir, key, o.out)
	} else if o.s1 != "" && o.s2 != "" {
		if _, sErr := os.Stat(o.key); sErr == nil {
			return fmt.Errorf("钥匙文件已存在，拒绝覆盖：%s / key file already exists: %s", o.key, o.key)
		}
		key, rErr := recoverKey2Of3(o.s1, o.s2)
		if rErr != nil {
			return rErr
		}
		res, err = restoreSuitcase(o.in, key, o.dir)
		if err == nil {
			if wErr := writePrivateBytes(o.key, key[:]); wErr != nil {
				return wErr
			}
		}
	} else {
		key, kErr := loadKey(o.key)
		if kErr != nil {
			return kErr
		}
		res, err = restoreSuitcase(o.in, key, o.dir)
	}
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func runNoKeyCommand(o options, stdin io.Reader, out io.Writer) (bool, error) {
	switch o.command {
	case "remember":
		return true, runRemember(o, stdin, out)
	case "suitcase":
		return true, runSuitcase(o, out)
	default:
		return false, nil
	}
}
