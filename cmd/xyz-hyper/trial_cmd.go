package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const trialUsage = `usage: xyz-hyper trial <register|assign|analyze|unblind> ...
  register --spec spec.json [--root DIR] [--private-file PATH] 预注册；公开 spec 只含材料承诺，打印其 sha256
  verify   --id X --ledger-head H                              核账、结论哈希与 spec 是否一致（analyze 之后 H 必填）
  assign   --id X --seed N [--root DIR] [--key-file PATH]      把两版贴成 X1/X2…，钥匙单独封存
  analyze  --id X --scores scores.tsv                          只按标签做置换检验；perms/perm_seed 已预注册，不接受命令行改
  unblind  --id X --ledger-head H [--key-file PATH]            结论写下后才揭盲；H 是 analyze 打印、由统计者交给钥匙保管方的账头（必填）
  只测软件/界面/文字/流程，不做医疗疗效试验（见 trials/README.md）`

// cmdTrial is the `xyz-hyper trial ...` entry point.
func cmdTrial(args []string) {
	os.Exit(runTrial(args[2:], ".", os.Stdout, os.Stderr))
}

// runTrial runs the trial subcommand and returns the process exit code
// (0 ok, 1 refused/failed, 2 usage, 3 not enough samples to judge).
func runTrial(args []string, defaultRoot string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	var fn func([]string, string, io.Writer, io.Writer) int
	switch args[0] {
	case "register":
		fn = trialRegisterCLI
	case "assign":
		fn = trialAssignCLI
	case "analyze":
		fn = trialAnalyzeCLI
	case "unblind":
		fn = trialUnblindCLI
	case "verify":
		fn = trialVerifyCLI
	default:
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	return fn(args[1:], defaultRoot, out, errw)
}

func trialFlags(name string, errw io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("trial "+name, flag.ContinueOnError)
	fs.SetOutput(errw)
	return fs
}

func trialFail(errw io.Writer, err error) int {
	fmt.Fprintln(errw, "trial:", err)
	return 1
}

type trialRegisterOpts struct{ root, spec, privateFile, nonce string }

func trialPrivatePath(root, id, privateFile string) string {
	if privateFile != "" {
		return privateFile
	}
	return trialDistributorPath(root, id, "private.sealed")
}

// splitTrialSpec turns the author's full spec into the public protocol (commitments only)
// and the private part (names, material, salt).
func splitTrialSpec(root string, s trialSpec, salt string) (trialPubSpec, trialPrivate, error) {
	pub := trialPubSpec{ID: s.ID, Hypothesis: s.Hypothesis, PrimaryReadout: s.PrimaryReadout, NPerArm: s.NPerArm, WinRule: s.WinRule, AA: s.AA, Perms: s.Perms, PermSeed: *s.PermSeed}
	for _, a := range s.Arms {
		c, err := trialMaterialCommit(root, salt, a)
		if err != nil {
			return pub, trialPrivate{}, err
		}
		pub.Arms = append(pub.Arms, trialPubArm{Commit: c})
	}
	return pub, trialPrivate{ID: s.ID, Salt: salt, Arms: s.Arms}, nil
}

func trialNewSalt(fixed string) (string, error) {
	if fixed != "" {
		return fixed, nil
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func runTrialRegister(o trialRegisterOpts, out io.Writer) error {
	raw, err := os.ReadFile(o.spec)
	if err != nil {
		return err
	}
	s, err := parseTrialSpec(raw)
	if err != nil {
		return err
	}
	salt, err := trialNewSalt(o.nonce)
	if err != nil {
		return err
	}
	pub, priv, err := splitTrialSpec(o.root, s, salt)
	if err != nil {
		return err
	}
	pubBytes, _ := json.MarshalIndent(pub, "", "  ")
	pubBytes = append(pubBytes, '\n')
	privBytes, _ := json.MarshalIndent(priv, "", "  ")
	if err := os.MkdirAll(filepath.Join(o.root, "trials"), 0o755); err != nil {
		return err
	}
	pp := trialPrivatePath(o.root, s.ID, o.privateFile)
	if err := trialOutsideTrials(o.root, pp); err != nil {
		return err
	}
	if err := os.Mkdir(trialDir(o.root, s.ID), 0o755); err != nil {
		return errors.New("这个 trial id 已经登记过，不许覆盖: " + s.ID)
	}
	sha := trialSHA(pubBytes)
	if err := os.MkdirAll(filepath.Dir(pp), 0o755); err != nil {
		return err
	}
	for path, body := range map[string][]byte{trialFilePath(o.root, s.ID, "spec.json"): pubBytes, trialFilePath(o.root, s.ID, "spec.sha256"): []byte(sha + "\n"), pp: append(privBytes, '\n')} {
		mode := os.FileMode(0o444)
		if path == pp {
			mode = 0o400
		}
		if err := os.WriteFile(path, body, mode); err != nil {
			return err
		}
		if path == pp {
			core.SecurePrivateFile(path) // WINACL：分发者私有文件，Windows 上 0400 只是只读位
		}
	}
	if _, err := trialLedgerAppend(o.root, s.ID, "register", "spec_sha256", sha); err != nil {
		return err
	}
	fmt.Fprintf(out, "已预注册 trial=%s spec_sha256=%s（请另记一份；之后改 spec 会被拒绝）\n", s.ID, sha)
	fmt.Fprintf(out, "公开 spec 只含材料的盐承诺（置换 perms=%d perm_seed=%d 也已预注册）；版本名与材料原文在分发者文件 %s，不在统计者目录里\n", s.Perms, *s.PermSeed, pp)
	return nil
}

func trialRegisterCLI(args []string, defRoot string, out, errw io.Writer) int {
	fs := trialFlags("register", errw)
	o := trialRegisterOpts{}
	fs.StringVar(&o.spec, "spec", "", "spec.json (full: with the two versions' names and material)")
	fs.StringVar(&o.root, "root", defRoot, "root holding trials/")
	fs.StringVar(&o.privateFile, "private-file", "", "where to put names+material (default distributor/<id>/private.sealed; never inside trials/)")
	fs.StringVar(&o.nonce, "nonce", "", "fixed commitment salt, for tests only (default random)")
	if fs.Parse(args) != nil || o.spec == "" {
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	if err := runTrialRegister(o, out); err != nil {
		return trialFail(errw, err)
	}
	return 0
}

func trialAssignCLI(args []string, defRoot string, out, errw io.Writer) int {
	fs := trialFlags("assign", errw)
	o := trialAssignOpts{}
	fs.StringVar(&o.id, "id", "", "trial id")
	fs.Int64Var(&o.seed, "seed", 0, "random seed (required; keep it with the key, never with the analyst)")
	fs.StringVar(&o.root, "root", defRoot, "root holding trials/")
	fs.StringVar(&o.keyFile, "key-file", "", "where to seal the key (default distributor/<id>/key.sealed)")
	fs.StringVar(&o.nonce, "nonce", "", "fixed nonce, for tests only (default random)")
	fs.StringVar(&o.privateFile, "private-file", "", "the distributor-only file written by register (default distributor/<id>/private.sealed)")
	fs.BoolVar(&o.allowLeak, "allow-name-in-material", false, "do not refuse when a version name appears in rater material")
	seeded := false
	if fs.Parse(args) != nil {
		return 2
	}
	fs.Visit(func(f *flag.Flag) { seeded = seeded || f.Name == "seed" })
	if o.id == "" || !seeded {
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	if err := runTrialAssign(o, out); err != nil {
		return trialFail(errw, err)
	}
	return 0
}

func trialAnalyzeCLI(args []string, defRoot string, out, errw io.Writer) int {
	fs := trialFlags("analyze", errw)
	o := trialAnalyzeOpts{}
	fs.StringVar(&o.id, "id", "", "trial id")
	fs.StringVar(&o.scores, "scores", "", "scores.tsv (label<TAB>score)")
	fs.StringVar(&o.root, "root", defRoot, "root holding trials/")
	fs.StringVar(&o.specSHA, "spec-sha", "", "sha256 you noted at register time (optional extra check)")
	if fs.Parse(args) != nil || o.id == "" || o.scores == "" {
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	code, err := runTrialAnalyze(o, out)
	if err != nil {
		return trialFail(errw, err)
	}
	return code
}

func trialUnblindCLI(args []string, defRoot string, out, errw io.Writer) int {
	fs := trialFlags("unblind", errw)
	o := trialUnblindOpts{}
	fs.StringVar(&o.id, "id", "", "trial id")
	fs.StringVar(&o.root, "root", defRoot, "root holding trials/")
	fs.StringVar(&o.keyFile, "key-file", "", "sealed key (default distributor/<id>/key.sealed)")
	fs.StringVar(&o.ledgerHead, "ledger-head", "", "ledger_head printed by analyze (optional extra check)")
	if fs.Parse(args) != nil || o.id == "" {
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	if err := runTrialUnblind(o, out); err != nil {
		return trialFail(errw, err)
	}
	return 0
}

func trialVerifyCLI(args []string, defRoot string, out, errw io.Writer) int {
	fs := trialFlags("verify", errw)
	var id, root, head string
	fs.StringVar(&id, "id", "", "trial id")
	fs.StringVar(&root, "root", defRoot, "root holding trials/")
	fs.StringVar(&head, "ledger-head", "", "ledger_head you noted (optional)")
	if fs.Parse(args) != nil || id == "" {
		fmt.Fprintln(errw, trialUsage)
		return 2
	}
	if err := runTrialVerify(root, id, head, out); err != nil {
		return trialFail(errw, err)
	}
	return 0
}
