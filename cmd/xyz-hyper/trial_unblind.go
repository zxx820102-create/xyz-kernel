package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// unblind：analyze 的结论写下之后才肯揭盲；先核钥匙没被换过（哈希对得上 assign 时的承诺），
// 再把标签对应写到结论文件末尾。

const trialUnblindMarker = "== 揭盲 =="

type trialUnblindOpts struct{ root, id, keyFile, ledgerHead string }

func trialConclusionField(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, key+": ") {
			return strings.TrimPrefix(line, key+": ")
		}
	}
	return ""
}

func trialRevealText(k trialKey, concl string) string {
	var b strings.Builder
	b.WriteString("\n" + trialUnblindMarker + "\n")
	for _, row := range k.Mapping {
		tw := ""
		if row.Twin {
			tw = "（A/A 孪生）"
		}
		fmt.Fprintf(&b, "%s = %s%s\n", row.Label, row.Arm, tw)
	}
	if w := trialConclusionField(concl, "winner_label"); w != "" {
		names := map[string]bool{}
		for _, row := range k.Mapping {
			for _, lab := range strings.Split(w, "+") {
				if row.Label == lab {
					names[row.Arm] = true
				}
			}
		}
		var arr []string
		for n := range names {
			arr = append(arr, n)
		}
		fmt.Fprintf(&b, "胜出：%s → %s\n", w, strings.Join(arr, ","))
	}
	return b.String()
}

// trialCheckKeyAgainstPublic is what only the key can prove: the spec hash it was made for,
// and which labels are A/A twins, must match the public files the analyst worked from.
func trialCheckKeyAgainstPublic(root, id string, k trialKey, specSHA string) error {
	if k.SpecSHA != specSHA {
		return errors.New("拒绝揭盲：钥匙是按另一份 spec 做的（spec 与 assign 时的不一致）")
	}
	raw, err := os.ReadFile(trialFilePath(root, id, "labels.tsv"))
	if err != nil {
		return err
	}
	l, err := parseTrialLabels(string(raw))
	if err != nil {
		return err
	}
	role := map[string]bool{}
	for _, lab := range l.Pair {
		role[lab] = true
	}
	if len(k.Mapping) != len(l.Labels) {
		return errors.New("拒绝揭盲：labels.tsv 的标签数与钥匙不一致")
	}
	for _, row := range k.Mapping {
		known := role[row.Label]
		isLabel := known
		for _, s := range l.Singles {
			isLabel = isLabel || s == row.Label
		}
		if !isLabel || known != row.Twin {
			return errors.New("拒绝揭盲：labels.tsv 的角色（谁是 A/A 孪生）与钥匙不一致，标签表被动过")
		}
	}
	return nil
}

func runTrialUnblind(o trialUnblindOpts, out io.Writer) error {
	_, specSHA, err := loadTrialSpec(o.root, o.id, "")
	if err != nil {
		return err
	}
	cpath := trialFilePath(o.root, o.id, trialConclusionFile)
	craw, err := os.ReadFile(cpath)
	if err != nil {
		return errors.New("拒绝揭盲：还没有 analyze 的结论文件（先 analyze，结论写下后才能揭盲）")
	}
	if strings.Contains(string(craw), trialUnblindMarker) {
		return errors.New("已经揭过盲了")
	}
	es, _, err := trialLedgerRead(o.root, o.id)
	if err != nil {
		return err
	}
	if o.ledgerHead == "" {
		return errors.New("拒绝揭盲：必须带 --ledger-head（analyze 打印的账头，由统计者交给钥匙保管方）；没有它，删掉账的最后一行也骗得过")
	}
	pin := trialLedgerFind(es, "analyze")
	if pin == nil || o.ledgerHead != pin.Hash {
		return errors.New("拒绝揭盲：--ledger-head 与账里 analyze 那一行的哈希不一致（账被截尾或重写过，或还没 analyze）")
	}
	if trialSHA(craw) != pin.Get("conclusion_sha256") {
		return errors.New("拒绝揭盲：结论文件与账里 analyze 钉下的哈希对不上（结论被改过，或账里没有 analyze 记录）")
	}
	core.WarnLoosePrivateFile(trialKeyPath(o.root, o.id, o.keyFile)) // WINACL
	kraw, err := os.ReadFile(trialKeyPath(o.root, o.id, o.keyFile))
	if err != nil {
		return fmt.Errorf("读不到钥匙: %w", err)
	}
	asg := trialLedgerFind(es, "assign")
	if ksha := trialSHA(kraw); asg == nil || ksha != asg.Get("key_commit") || ksha != trialConclusionField(string(craw), "key_commit") {
		return errors.New("拒绝揭盲：钥匙与 assign 时的承诺哈希对不上（钥匙被换过？）")
	}
	var k trialKey
	if err := json.Unmarshal(kraw, &k); err != nil {
		return err
	}
	if err := trialCheckKeyAgainstPublic(o.root, o.id, k, specSHA); err != nil {
		return err
	}
	rev := trialRevealText(k, string(craw))
	if err := os.WriteFile(cpath, append(craw, []byte(rev)...), 0o644); err != nil {
		return err
	}
	if _, err := trialLedgerAppend(o.root, o.id, "unblind", "conclusion_final_sha256", trialSHA(append(craw, []byte(rev)...))); err != nil {
		return err
	}
	fmt.Fprint(out, rev)
	return nil
}

// runTrialVerify re-checks the whole paper trail: hash chain, spec, labels, and the
// conclusion (before or after unblinding) against what the ledger pinned.
func runTrialVerify(root, id, ledgerHead string, out io.Writer) error {
	if _, _, err := loadTrialSpec(root, id, ""); err != nil {
		return err
	}
	es, head, err := trialLedgerRead(root, id)
	if err != nil {
		return err
	}
	pin := trialLedgerFind(es, "analyze")
	if ledgerHead == "" && (pin != nil || trialLedgerFind(es, "unblind") != nil) {
		return errors.New("verify 必须带 --ledger-head（analyze 打印的账头）")
	}
	if pin != nil && ledgerHead != pin.Hash {
		return errors.New("账头与你手记的 ledger_head 不一致：账被截尾或重写过")
	}
	if pin == nil && ledgerHead != "" && !trialLedgerHasHead(root, id, ledgerHead) {
		return errors.New("账头与你手记的 ledger_head 不一致：账被截尾或重写过")
	}
	if pin != nil {
		craw, err := os.ReadFile(trialFilePath(root, id, trialConclusionFile))
		if err != nil {
			return errors.New("账里有 analyze 记录，但结论文件不在")
		}
		want := pin.Get("conclusion_sha256")
		if ub := trialLedgerFind(es, "unblind"); ub != nil {
			want = ub.Get("conclusion_final_sha256")
		}
		if trialSHA(craw) != want {
			return errors.New("结论文件与账里钉下的哈希不一致：结论被改过")
		}
	}
	fmt.Fprintf(out, "核过：账 %d 行哈希链完好，spec/labels/结论与账一致 ledger_head=%s\n", len(es), head)
	return nil
}
