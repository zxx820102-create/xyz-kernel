package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// assign：把两版随机贴成不透明标签 X1/X2…；评分者只拿到 blind/ 下按标签命名的材料；
// 标签↔版本的对应只写进 key.sealed（0400，可用 --key-file 放到第三方手里），
// 标签表 labels.tsv 里只有标签、角色和两个哈希，没有对应关系。

type trialKeyRow struct {
	Label    string `json:"label"`
	ArmIndex int    `json:"arm_index"`
	Arm      string `json:"arm"`
	Twin     bool   `json:"aa_twin"`
}

type trialKey struct {
	ID      string        `json:"id"`
	SpecSHA string        `json:"spec_sha256"`
	Seed    int64         `json:"seed"`
	Nonce   string        `json:"nonce"`
	TwinArm int           `json:"aa_twin_arm"` // -1 when there is no A/A control
	Mapping []trialKeyRow `json:"mapping"`
}

type trialAssignOpts struct {
	root, id, keyFile, nonce, privateFile string
	seed                                  int64
	allowLeak                             bool
}

func trialKeyPath(root, id, keyFile string) string {
	if keyFile != "" {
		return keyFile
	}
	return trialDistributorPath(root, id, "key.sealed")
}

// buildTrialKey decides, from the seed alone, which opaque label each version gets and
// (with A/A) which version is shown twice. Same seed -> same table.
func buildTrialKey(s trialSpec, specSHA string, seed int64, nonce string) trialKey {
	r := &simRNG{s: uint64(seed)}
	r.next()
	k := trialKey{ID: s.ID, SpecSHA: specSHA, Seed: seed, Nonce: nonce, TwinArm: -1}
	items := []trialKeyRow{{ArmIndex: 0}, {ArmIndex: 1}}
	if s.AA {
		k.TwinArm = r.intn(2)
		items = append(items, trialKeyRow{ArmIndex: k.TwinArm, Twin: true})
		items[k.TwinArm].Twin = true
	}
	for i, pi := range r.perm(len(items)) {
		row := items[pi]
		row.Label = fmt.Sprintf("X%d", i+1)
		row.Arm = s.Arms[row.ArmIndex].Name
		k.Mapping = append(k.Mapping, row)
	}
	return k
}

func trialCopyTree(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return trialCopyFile(src, filepath.Join(dst, "material"+filepath.Ext(src)))
	}
	return filepath.WalkDir(src, func(p string, d os.DirEntry, werr error) error {
		if werr != nil || d.Type()&os.ModeSymlink != 0 {
			return werr
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		return trialCopyFile(p, filepath.Join(dst, rel))
	})
}

func trialCopyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func trialMaterialize(o trialAssignOpts, s trialSpec, k trialKey) error {
	for _, row := range k.Mapping {
		dst := filepath.Join(trialDir(o.root, o.id), "blind", row.Label)
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		arm := s.Arms[row.ArmIndex]
		if arm.Text != "" {
			if err := os.WriteFile(filepath.Join(dst, "material.txt"), []byte(arm.Text+"\n"), 0o644); err != nil {
				return err
			}
			continue
		}
		src := arm.Path
		if !filepath.IsAbs(src) {
			src = filepath.Join(o.root, src)
		}
		if err := trialCopyTree(src, dst); err != nil {
			return fmt.Errorf("复制评分材料 %s 失败: %w", arm.Path, err)
		}
	}
	return nil
}

// trialFindLeak looks for a version's name inside the blinded material: a name like
// "before" printed on the page would un-blind the raters.
func trialFindLeak(blindDir string, s trialSpec) string {
	var hit string
	_ = filepath.WalkDir(blindDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || hit != "" {
			return nil
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(blindDir, p)
		low := strings.ToLower(string(raw)) + "\n" + strings.ToLower(rel)
		for _, a := range s.Arms {
			for _, w := range []string{a.Name, a.Desc} {
				if len([]rune(w)) >= 3 && strings.Contains(low, strings.ToLower(w)) {
					hit = fmt.Sprintf("%s 里出现版本名/说明 %q", rel, w)
				}
			}
		}
		return nil
	})
	return hit
}

func trialWriteAssignFiles(o trialAssignOpts, k trialKey, keyBytes []byte) (commit, labelsSHA string, err error) {
	commit = trialSHA(keyBytes)
	var lb, rs strings.Builder
	fmt.Fprintf(&lb, "# trial=%s\n# spec_sha256=%s\n# key_commit=%s\nlabel\trole\n", o.id, k.SpecSHA, commit)
	rs.WriteString("label\tmaterial\tscore\n")
	for _, row := range k.Mapping {
		role := "arm"
		if row.Twin {
			role = "pair"
		}
		fmt.Fprintf(&lb, "%s\t%s\n", row.Label, role)
		fmt.Fprintf(&rs, "%s\tblind/%s/\t\n", row.Label, row.Label)
	}
	files := map[string]string{"labels.tsv": lb.String(), "blind/rater-sheet.tsv": rs.String()}
	for name, body := range files {
		if err := os.WriteFile(trialFilePath(o.root, o.id, name), []byte(body), 0o644); err != nil {
			return "", "", err
		}
	}
	return commit, trialSHA([]byte(lb.String())), nil
}

// trialLoadPrivate reads the distributor-only file and proves the material is still exactly
// what was committed to in the preregistered public spec.
func trialLoadPrivate(o trialAssignOpts, pub trialPubSpec, specSHA string) (trialSpec, error) {
	raw, err := os.ReadFile(trialPrivatePath(o.root, o.id, o.privateFile))
	if err != nil {
		return trialSpec{}, fmt.Errorf("读不到分发者文件（register 时写下的 private.sealed；assign 要由分发者来跑）: %w", err)
	}
	var priv trialPrivate
	if err := json.Unmarshal(raw, &priv); err != nil || priv.ID != o.id || len(priv.Arms) != 2 {
		return trialSpec{}, errors.New("分发者文件格式不对或不属于这个试验")
	}
	for i, a := range priv.Arms {
		c, err := trialMaterialCommit(o.root, priv.Salt, a)
		if err != nil {
			return trialSpec{}, err
		}
		if c != pub.Arms[i].Commit {
			return trialSpec{}, fmt.Errorf("第 %d 版的材料与预注册的承诺对不上（材料在登记后被换过？）", i+1)
		}
	}
	s := pub.core()
	s.Arms = priv.Arms
	return s, nil
}

func validateTrialAssignPreconditions(o trialAssignOpts, keyPath string) error {
	for _, p := range []string{trialFilePath(o.root, o.id, "labels.tsv"), keyPath} {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("已经 assign 过（%s 已存在）：不许重贴标签", filepath.Base(p))
		}
	}
	for _, p := range []string{keyPath, trialPrivatePath(o.root, o.id, o.privateFile)} {
		if err := trialOutsideTrials(o.root, p); err != nil {
			return err
		}
	}
	return nil
}

func runTrialAssign(o trialAssignOpts, out io.Writer) error {
	pub, sha, err := loadTrialSpec(o.root, o.id, "")
	if err != nil {
		return err
	}
	keyPath := trialKeyPath(o.root, o.id, o.keyFile)
	if err := validateTrialAssignPreconditions(o, keyPath); err != nil {
		return err
	}
	s, err := trialLoadPrivate(o, pub, sha)
	if err != nil {
		return err
	}
	nonce := o.nonce
	if nonce == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		nonce = hex.EncodeToString(b)
	}
	k := buildTrialKey(s, sha, o.seed, nonce)
	if err := os.MkdirAll(trialFilePath(o.root, o.id, "blind"), 0o755); err != nil {
		return err
	}
	if err := trialMaterialize(o, s, k); err != nil {
		return err
	}
	if leak := trialFindLeak(trialFilePath(o.root, o.id, "blind"), s); leak != "" && !o.allowLeak {
		return errors.New("评分材料会泄露版本：" + leak + "（先把材料里的版本名去掉，或加 --allow-name-in-material）")
	}
	keyBytes, err := json.MarshalIndent(k, "", "  ")
	if err != nil {
		return err
	}
	keyBytes = append(keyBytes, '\n')
	commit, labelsSHA, err := trialWriteAssignFiles(o, k, keyBytes)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(keyPath, keyBytes, 0o400); err != nil {
		return err
	}
	core.SecurePrivateFile(keyPath) // WINACL：Windows 上 0400 只是只读位
	if _, err := trialLedgerAppend(o.root, o.id, "assign", "key_commit", commit, "labels_sha256", labelsSHA); err != nil {
		return err
	}
	labels := make([]string, len(k.Mapping))
	for i, r := range k.Mapping {
		labels[i] = r.Label
	}
	fmt.Fprintf(out, "已贴标签 trial=%s labels=%s spec_sha256=%s key_commit=%s\n", o.id, strings.Join(labels, ","), sha, commit)
	fmt.Fprintf(out, "评分者只拿 %s；钥匙在 %s，analyze 不会读它\n", trialFilePath(o.root, o.id, "blind"), filepath.Base(keyPath))
	return nil
}
