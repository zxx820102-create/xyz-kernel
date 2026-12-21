package main

import (
	"errors"
	"fmt"
	"io"
	"time"
)

const forgetHeadRunes = 40

// forgetHead 让人认出要删的是哪条：终端里给原文开头；管道、文件里不给原文（和 show、search 同一条隐私规矩）。
func forgetHead(r record, tty bool) string {
	if tty {
		return "开头：「" + textHead(r["text"], forgetHeadRunes) + "」\n"
	}
	return "（原文只在终端里显示；要核对删的是哪条，请在终端里运行这条命令。 / The text shows only in a terminal; to check which memory this is, run this command in a terminal.）\n"
}

// resolveForgetRef 把 o.id（可能是搜索里显示的短 ID）变成完整 ID。活的记录和已删过的旧副本一起算候选：
// 同前缀有两条就是「不止一条」。proceed=false 时什么都不要删：没对上就说「库里没有这个 ID」（和完整 ID 没找到一样不报错），
// 对上多条就把候选列到 out 并返回 errAmbiguous。
func resolveForgetRef(snap *vaultSnapshot, o options, out io.Writer) (id string, proceed bool, err error) {
	ids := make([]string, 0, len(snap.byID)+len(snap.hidden))
	for id := range snap.byID {
		ids = append(ids, id)
	}
	for id := range snap.hidden {
		ids = append(ids, id)
	}
	id, err = resolveIDPrefix(ids, o.id)
	switch {
	case err == nil:
		return id, true, nil
	case !errors.Is(err, errAmbiguous):
		_, werr := fmt.Fprintln(out, forgetAbsentPreview)
		return "", false, werr
	}
	var amb *idAmbiguous
	if errors.As(err, &amb) {
		for _, c := range amb.cands {
			fmt.Fprint(out, candidateLine(snap, c, o.outTTY))
		}
	}
	return "", false, err
}

func candidateLine(snap *vaultSnapshot, id string, tty bool) string {
	r := snap.byID[id]
	if r == nil {
		return fmt.Sprintf("  %s  （已删除过的旧副本 / a copy already forgotten）\n", id)
	}
	when := "时间不明"
	if t, ok := snap.timeOf(id); ok {
		when = t.In(searchLoc).Format(time.DateTime)
	}
	s := fmt.Sprintf("  %s  %s · %s · %s\n", id, termSafe(r["source"], false), r["role"], when)
	if tty {
		s += "    " + forgetHead(r, true)
	}
	return s
}
