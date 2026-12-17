package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 预注册：假设、主读数、每组样本数、判胜规则、两版（arms）、是否含 A/A 对照，
// 全写进 spec.json，sha256 一记下就不许再改；analyze/unblind 每次都重算核对。
// 只测软件、界面、文字、流程；不做任何医疗疗效试验（见 trials/README.md）。

type trialArm struct {
	Name string `json:"name"`           // 给人看、揭盲时用；不会出现在评分材料里
	Desc string `json:"desc,omitempty"` // 同上，只给登记的人
	Path string `json:"path,omitempty"` // 评分材料：文件或目录（相对 --root 或绝对路径）
	Text string `json:"text,omitempty"` // 评分材料：直接给一段文字（与 path 二选一）
}

type trialWinRule struct {
	Direction string  `json:"direction"` // higher_better | lower_better
	Alpha     float64 `json:"alpha"`
	MinEffect float64 `json:"min_effect"`
	Text      string  `json:"text,omitempty"`
}

type trialSpec struct {
	ID             string       `json:"id"`
	Hypothesis     string       `json:"hypothesis"`
	PrimaryReadout string       `json:"primary_readout"`
	NPerArm        int          `json:"n_per_arm"`
	WinRule        trialWinRule `json:"win_rule"`
	Arms           []trialArm   `json:"arms"`
	AA             bool         `json:"aa"`
	Perms          int          `json:"perms,omitempty"`     // 置换/自助次数，预注册；缺省 10000，不得少于 10000
	PermSeed       *int64       `json:"perm_seed,omitempty"` // 置换种子，预注册；缺省 1
}

const (
	trialMinPerms     = 10000
	trialMaxPerms     = 5000000
	trialDefaultPerms = 10000
)

var trialIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func trialSHA(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func parseTrialSpec(raw []byte) (trialSpec, error) {
	var s trialSpec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("spec 不是合法 JSON 或有未知字段: %w", err)
	}
	if s.Perms == 0 {
		s.Perms = trialDefaultPerms
	}
	if s.PermSeed == nil {
		one := int64(1)
		s.PermSeed = &one
	}
	return s, s.validate()
}

// trialPubArm is what the (statistician-visible) public spec keeps of a version: only a
// salted commitment to its material, never the text/path/name.
type trialPubArm struct {
	Commit string `json:"material_commit"`
}

// trialPubSpec is the preregistered protocol that is hashed and shown to everyone.
type trialPubSpec struct {
	ID             string        `json:"id"`
	Hypothesis     string        `json:"hypothesis"`
	PrimaryReadout string        `json:"primary_readout"`
	NPerArm        int           `json:"n_per_arm"`
	WinRule        trialWinRule  `json:"win_rule"`
	AA             bool          `json:"aa"`
	Perms          int           `json:"perms"`
	PermSeed       int64         `json:"perm_seed"`
	Arms           []trialPubArm `json:"arms"`
}

// trialPrivate is what only the distributor (the key holder) sees: the versions' names and
// materials plus the salt of the commitments.
type trialPrivate struct {
	ID   string     `json:"id"`
	Salt string     `json:"salt"`
	Arms []trialArm `json:"arms"`
}

func parseTrialPub(raw []byte) (trialPubSpec, error) {
	var p trialPubSpec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("spec 不是合法 JSON 或有未知字段: %w", err)
	}
	if len(p.Arms) != 2 {
		return p, errors.New("公开 spec 的 arms 须恰好 2 个")
	}
	return p, p.core().validateCore()
}

func (p trialPubSpec) core() trialSpec {
	seed := p.PermSeed
	return trialSpec{ID: p.ID, Hypothesis: p.Hypothesis, PrimaryReadout: p.PrimaryReadout, NPerArm: p.NPerArm, WinRule: p.WinRule, AA: p.AA, Perms: p.Perms, PermSeed: &seed}
}

func (s trialSpec) validate() error {
	if err := s.validateCore(); err != nil {
		return err
	}
	return s.validateArms()
}

func (s trialSpec) validateCore() error {
	switch {
	case !trialIDRe.MatchString(s.ID):
		return errors.New("spec.id 须为 1-64 位字母数字/_/-，且不能以 - 或 _ 开头")
	case strings.TrimSpace(s.Hypothesis) == "" || strings.TrimSpace(s.PrimaryReadout) == "":
		return errors.New("spec 必须写明 hypothesis（假设）与 primary_readout（主读数）")
	case s.WinRule.Direction != "higher_better" && s.WinRule.Direction != "lower_better":
		return errors.New("win_rule.direction 须为 higher_better 或 lower_better")
	case !(s.WinRule.Alpha > 0 && s.WinRule.Alpha < 1) || s.WinRule.MinEffect < 0:
		return errors.New("win_rule.alpha 须在 (0,1)，min_effect 须 >= 0")
	case s.Perms < trialMinPerms || s.Perms > trialMaxPerms:
		return fmt.Errorf("perms 须在 %d..%d（预注册；次数太少会让 p 值抖动、可被挑）", trialMinPerms, trialMaxPerms)
	case s.NPerArm < 2:
		return errors.New("n_per_arm 须 >= 2")
	case trialMinTwoSidedP(s.NPerArm, s.NPerArm) > s.WinRule.Alpha:
		return fmt.Errorf("n_per_arm=%d 太小：置换检验永远给不出小于 alpha=%g 的 p，开测前就注定不够判", s.NPerArm, s.WinRule.Alpha)
	}
	return nil
}

func (s trialSpec) validateArms() error {
	if len(s.Arms) != 2 {
		return fmt.Errorf("v1 只比两版（arms 须恰好 2 个，现 %d 个）；A/A 对照用 aa:true", len(s.Arms))
	}
	if strings.EqualFold(s.Arms[0].Name, s.Arms[1].Name) {
		return errors.New("两版 arms 的 name 不能相同")
	}
	for _, a := range s.Arms {
		if strings.TrimSpace(a.Name) == "" {
			return errors.New("每个 arm 都要有 name")
		}
		if (a.Path == "") == (a.Text == "") {
			return fmt.Errorf("arm %q 须在 path 与 text 中恰好给一个（评分材料）", a.Name)
		}
	}
	return nil
}

// trialResolve makes p absolute and resolves symlinks in its longest existing prefix, so a
// not-yet-created file under a symlinked directory is judged by where it really lands.
func trialResolve(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rest := ""
	for cur := abs; ; cur = filepath.Dir(cur) {
		if _, err := os.Lstat(cur); err == nil {
			real, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			return filepath.Join(real, rest), nil
		}
		if filepath.Dir(cur) == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}

// trialOutsideTrials: sealed files (names+material, key) must never sit inside the trials/
// tree, which is where the analyst works. Symlinks are resolved first and the comparison is
// case-insensitive (macOS volumes are: TRIALS/t1 is the same folder as trials/t1).
func trialOutsideTrials(root, p string) error {
	absT, e1 := trialResolve(filepath.Join(root, "trials"))
	absP, e2 := trialResolve(p)
	if e1 != nil || e2 != nil {
		return errors.New("路径无法解析")
	}
	lt, lp := strings.ToLower(absT), strings.ToLower(absP)
	if lp == lt || strings.HasPrefix(lp, lt+string(filepath.Separator)) {
		return fmt.Errorf("密封件不许放在统计者的 trials/ 目录里（%s，解析符号链接、不分大小写后落在 trials/ 内）；请放到分发者专属位置（默认 distributor/<id>/）", p)
	}
	return nil
}

// trialStrayIn lists everything in the analyst's trial directory that is not on the
// whitelist of known files: any extra file (whatever its name or suffix) could be a key.
func trialStrayIn(root, id string) []string {
	known := map[string]bool{"spec.json": true, "spec.sha256": true, "labels.tsv": true, trialLedgerName: true, trialConclusionFile: true}
	var out []string
	es, _ := os.ReadDir(trialDir(root, id))
	for _, e := range es {
		switch {
		case e.Name() == "blind" && e.IsDir():
			out = append(out, trialStrayInBlind(root, id)...)
		case !known[e.Name()] || !e.Type().IsRegular():
			out = append(out, e.Name())
		}
	}
	return out
}

func trialStrayInBlind(root, id string) []string {
	known := map[string]bool{}
	if raw, err := os.ReadFile(trialFilePath(root, id, "labels.tsv")); err == nil {
		if l, err := parseTrialLabels(string(raw)); err == nil {
			for _, lab := range l.Labels {
				known[lab] = true
			}
		}
	}
	var out []string
	es, _ := os.ReadDir(trialFilePath(root, id, "blind"))
	for _, e := range es {
		okDir := known[e.Name()] && e.IsDir()
		if !okDir && !(e.Name() == "rater-sheet.tsv" && e.Type().IsRegular()) {
			out = append(out, "blind/"+e.Name())
		}
	}
	return out
}

func trialDistributorPath(root, id, name string) string {
	return filepath.Join(root, "distributor", id, name)
}

func trialDir(root, id string) string { return filepath.Join(root, "trials", id) }

func trialFilePath(root, id, name string) string { return filepath.Join(trialDir(root, id), name) }

// trialLabels is the parsed non-secret label table written by assign.
type trialLabels struct {
	SpecSHA, KeyCommit string
	Labels             []string
	Pair               []string // the two A/A twin labels (same version, unknown which); empty without A/A
	Singles            []string
}

func parseTrialLabels(raw string) (trialLabels, error) {
	var l trialLabels
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "# spec_sha256="):
			l.SpecSHA = strings.TrimPrefix(line, "# spec_sha256=")
		case strings.HasPrefix(line, "# key_commit="):
			l.KeyCommit = strings.TrimPrefix(line, "# key_commit=")
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "label\t"):
		default:
			f := strings.Split(line, "\t")
			if len(f) != 2 || (f[1] != "arm" && f[1] != "pair") {
				return l, fmt.Errorf("labels.tsv 行不合法: %q", line)
			}
			l.Labels = append(l.Labels, f[0])
			if f[1] == "pair" {
				l.Pair = append(l.Pair, f[0])
			} else {
				l.Singles = append(l.Singles, f[0])
			}
		}
	}
	if l.SpecSHA == "" || l.KeyCommit == "" || len(l.Labels) < 2 {
		return l, errors.New("labels.tsv 缺 spec_sha256/key_commit 或标签不足")
	}
	return l, nil
}

// loadTrialSpec re-hashes the public spec.json and cross-checks every place the hash was
// recorded: spec.sha256, the ledger (register entry; assign entry for labels.tsv), labels.tsv,
// and an optional --spec-sha the caller kept from the register printout.
func loadTrialSpec(root, id, wantSHA string) (trialPubSpec, string, error) {
	raw, err := os.ReadFile(trialFilePath(root, id, "spec.json"))
	if err != nil {
		return trialPubSpec{}, "", fmt.Errorf("没有这个试验（先 register）: %w", err)
	}
	got := trialSHA(raw)
	rec, err := os.ReadFile(trialFilePath(root, id, "spec.sha256"))
	if err != nil || strings.TrimSpace(string(rec)) != got {
		return trialPubSpec{}, got, errors.New("spec 被改动：spec.json 的 sha256 与预注册记录（spec.sha256）不一致，拒绝")
	}
	if wantSHA != "" && wantSHA != got {
		return trialPubSpec{}, got, errors.New("spec 被改动：与你手里记下的 --spec-sha 不一致，拒绝")
	}
	if err := trialCheckLedgerAgainstFiles(root, id, got); err != nil {
		return trialPubSpec{}, got, err
	}
	p, err := parseTrialPub(raw)
	return p, got, err
}

func trialCheckLedgerAgainstFiles(root, id, specSHA string) error {
	es, _, err := trialLedgerRead(root, id)
	if err != nil {
		return err
	}
	reg := trialLedgerFind(es, "register")
	if reg == nil || reg.Get("spec_sha256") != specSHA {
		return errors.New("spec 被改动：与账（ledger.log）里 register 记下的 sha256 不一致，拒绝")
	}
	lraw, err := os.ReadFile(trialFilePath(root, id, "labels.tsv"))
	if err != nil {
		return nil // 还没 assign
	}
	l, perr := parseTrialLabels(string(lraw))
	asg := trialLedgerFind(es, "assign")
	switch {
	case perr != nil || l.SpecSHA != specSHA:
		return errors.New("spec 被改动：与 assign 时记在 labels.tsv 的 sha256 不一致，拒绝")
	case asg == nil || asg.Get("labels_sha256") != trialSHA(lraw) || asg.Get("key_commit") != l.KeyCommit:
		return errors.New("labels.tsv 被改动：与账里 assign 记下的哈希不一致，拒绝")
	}
	return nil
}

// ---- 材料的盐承诺：公开 spec 里只放承诺，材料原文与版本名放进只给分发者的 private 文件 ----

func trialTreeHash(src string) (string, error) {
	st, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		b, err := os.ReadFile(src)
		return trialSHA(b), err
	}
	var lines []string
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return werr
		}
		b, rerr := os.ReadFile(p)
		rel, _ := filepath.Rel(src, p)
		lines = append(lines, rel+"\t"+trialSHA(b))
		return rerr
	})
	sort.Strings(lines)
	return trialSHA([]byte(strings.Join(lines, "\n"))), err
}

func trialMaterialSrc(root string, a trialArm) string {
	if filepath.IsAbs(a.Path) {
		return a.Path
	}
	return filepath.Join(root, a.Path)
}

func trialMaterialCommit(root, salt string, a trialArm) (string, error) {
	if a.Text != "" {
		return trialSHA([]byte(salt + "\ntext\n" + a.Text)), nil
	}
	h, err := trialTreeHash(trialMaterialSrc(root, a))
	if err != nil {
		return "", fmt.Errorf("读不到评分材料 %s: %w", a.Path, err)
	}
	return trialSHA([]byte(salt + "\npath\n" + h)), nil
}
