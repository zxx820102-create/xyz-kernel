package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const (
	forgetWarning   = "这条记忆会从本机删除，无法恢复。之前导出的文件、你自己做的备份、导入前的原始文件，不在本机库里，这次删除碰不到它们。曾经交给 AI 读过的内容，在 AI 那边的对话记录里，这里删不到。macOS 的 APFS 本地快照和 SSD 上的旧数据块，系统不保证马上擦掉。"
	forgetWarningEN = "This removes the memory from the local vault. You cannot undo it. Previous exports, your backups and the original files you imported are outside the vault and remain unchanged. This cannot remove content already shared with an AI from its chat history. The system does not guarantee immediate erasure of local APFS snapshots on macOS or old data blocks on SSDs."
)

// Candidate wording (候选措辞，待项目负责人定). Without a receipt nothing records the ID, so
// a later read cannot tell that an old copy of the volume holds it.
const noReceiptCaveat = "不留回执的提醒：没有回执，库就认不出这条。以后如果这一卷更早的旧副本（备份、整夹拷贝）放回库里，这条会重新出现，而且不会有提示。 / No-receipt note: with no receipt the vault cannot recognise this memory. If an earlier copy of this volume (a backup or a folder copy) is put back later, it comes back, with no warning.\n"

const forgetAbsentPreview = "本机库里没有这个 ID，什么都没删。 / No memory with this ID in the local vault; nothing was deleted."

// errForgetPending ends a preview with a non-zero exit: nothing was deleted.
var errForgetPending = errors.New("还没删。确认要删，请在同一条命令后面加 --yes 再运行一次。 / Not deleted yet. To delete, run the same command again with --yes.")

func forgetResultText(n int, receipt bool) string {
	switch {
	case n == 0:
		return "本机库里没有这个 ID，删除了 0 条（可能之前已经删过）。 / Deleted 0: no memory with this ID in the local vault (it may have been deleted already).\n"
	case !receipt:
		return fmt.Sprintf("已删除 %d 条记忆，按 --no-receipt 没有留删除回执。 / Deleted %d memory; no receipt kept (--no-receipt).\n", n, n) + noReceiptCaveat
	}
	return fmt.Sprintf("已删除 %d 条记忆。 / Deleted %d memory.\n", n, n) +
		"删除回执（只有校验值和时间，没有正文）存在库目录的 " + forgetReceiptFile + " 里，以后可用 --verify-receipt 核对。 / A deletion receipt (keyed check values and the time, no text) is kept in " + forgetReceiptFile + " in the vault folder; check it later with --verify-receipt.\n"
}

func receiptResultText(match bool) string {
	if match {
		return "找到这条 ID 的删除回执：它已经从本机库删除过。 / Deletion receipt found: this ID was deleted from the local vault.\n"
	}
	return "没有找到这条 ID 的删除回执。 / No deletion receipt for this ID.\n"
}

// The ID is a full 64-character ID, or the first 8 or more characters search shows (id:...).
// A prefix is resolved against the vault in runForget and counts only when exactly one record has it.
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
		case o.id == "" && isIDRef(arg):
			o.id = normalizeIDRef(arg)
		default:
			return options{}, badForgetArg(arg, o.id != "")
		}
	}
	return resolveForgetOptions(o)
}

// badForgetArg says in one sentence why this word is not usable as the ID (the usage follows from cmdUsage).
func badForgetArg(arg string, haveID bool) error {
	switch {
	case haveID && isIDRef(arg):
		return cmdUsage("forget", "一次只能删一条，只写一个 ID。", "Forget one memory at a time: give a single ID.")
	case strings.HasPrefix(arg, "-"):
		return errUsage // diagnoseUsage names the unknown option
	case isHexLike(arg):
		return cmdUsage("forget", "ID 太短：至少写 8 位（search 里 id: 后面那串就行），什么都没删。", "That ID is too short: give at least 8 characters (the id: shown by search is enough); nothing was deleted.")
	}
	return cmdUsage("forget", "「"+termSafe(arg, false)+"」不像一个 ID，什么都没删。ID 是 search 里 id: 后面那串字母数字。", "That does not look like an ID; nothing was deleted. Use the characters after id: in search.")
}

func isHexLike(s string) bool {
	s = normalizeIDRef(s)
	return s != "" && strings.Trim(s, "0123456789abcdef") == ""
}

func resolveForgetOptions(o options) (options, error) {
	switch {
	case o.id == "":
		return options{}, cmdUsage("forget", "没写要删的 ID，什么都没删。", "No ID given; nothing was deleted.")
	case (o.yes || o.noReceipt) && o.verifyReceipt:
		return options{}, cmdUsage("forget", "--verify-receipt 只是查回执，不能和 --yes、--no-receipt 一起用。", "--verify-receipt only checks a receipt; do not combine it with --yes or --no-receipt.")
	case o.verifyReceipt && len(o.id) < 64:
		return options{}, cmdUsage("forget", "查回执要写完整的 64 位 ID，不能用短 ID。", "Checking a receipt needs the full 64-character ID, not a short one.")
	case (o.key == "") != (o.dir == ""):
		return options{}, cmdUsage("forget", "--key 和 --dir 要一起写，或者都不写。", "Give --key and --dir together, or neither.")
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

func previewCaveat(o options) string {
	if o.noReceipt {
		return noReceiptCaveat
	}
	return ""
}

// forgottenCopyText: 候选措辞，待项目负责人定。
const forgottenCopyText = "这句话已经忘掉过，当时它在这个库里是另一个编号；这个编号的一份还留在旧卷里，读的时候不显示。想把它也清掉，对这个编号再运行一次 forget。 / This sentence was already forgotten here, under another ID. A copy with this ID is still in an old volume and is not shown; run forget on this ID to clear it.\n"

func runVerifyReceipt(o options, key [32]byte, out io.Writer) error {
	match, err := verifyForgetReceipt(o.dir, key, o.id)
	if err != nil {
		return err
	}
	text := receiptResultText(match)
	if snap, err := defaultVaultCache.snapshot(o.dir, key); err == nil && !match && len(snap.hidden[o.id]) > 0 {
		text = forgottenCopyText
	}
	_, err = fmt.Fprint(out, text)
	return err
}

func runForget(o options, key [32]byte, out io.Writer) error {
	if !o.verifyReceipt && len(o.id) < 64 {
		snap, err := defaultVaultCache.snapshot(o.dir, key)
		if err != nil {
			return err
		}
		id, proceed, err := resolveForgetRef(snap, o, out)
		if !proceed {
			return err
		}
		o.id = id
		if o.yes {
			fmt.Fprintf(out, "对上的完整 ID：%s\n", id)
		}
	}
	if o.verifyReceipt {
		return runVerifyReceipt(o, key, out)
	}
	if !o.yes {
		snap, err := defaultVaultCache.snapshot(o.dir, key)
		if err != nil {
			return err
		}
		o.id = snap.shown(o.id)
		if r := snap.byID[o.id]; r != nil {
			if _, err = fmt.Fprintf(out, "id=%s source=%s role=%s\n%s%s\n%s", o.id, termSafe(r["source"], false), r["role"], forgetHead(r, o.outTTY), forgetWarning, previewCaveat(o)); err != nil {
				return err
			}
			return errForgetPending
		}
		if vols := snap.hidden[o.id]; len(vols) > 0 {
			if _, err = fmt.Fprint(out, forgottenCopyPreview(o.id, vols, vaultRef{key: o.key, dir: o.dir})); err != nil {
				return err
			}
			return errForgetPending
		}
		_, err = fmt.Fprintln(out, forgetAbsentPreview)
		return err
	}
	same := sameMessage(o.dir, key, o.id)
	n, err := forgetRecord(o.dir, key, o.id, o.forgetOptions)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprint(out, forgetResultText(n, !o.noReceipt)); err != nil || n == 0 {
		return err
	}
	snap, err := defaultVaultCache.snapshot(o.dir, key)
	if err != nil {
		return err
	}
	for _, id := range snap.retelling(same...) {
		fmt.Fprintf(out, "还有一条改主意的话里也写着它，想一起忘掉就再对它运行 forget / a later change still mentions it; forget that too if you wish: id:%s %s\n", id[:shortIDLen], textHead(sentenceOf(snap.byID[id]), laterHead))
	}
	return nil
}
