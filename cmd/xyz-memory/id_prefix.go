package main

// 短 ID：search 每条结果只显示 ID 的前 12 位（id:xxxxxxxxxxxx）。删除、查看、前后文接受这个前缀，
// 但只在「库里恰好一条对上」时才认；对上多条或一条都没有，都不动手。

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// 8 到 64 位十六进制；8 位是 minIDPrefix（search_window.go），再短就太容易撞上别的记录。
var idRefRe = regexp.MustCompile("^[0-9a-f]{8,64}$")

// normalizeIDRef 转小写、去空白、去掉从搜索结果里连带复制的「id:」。
func normalizeIDRef(ref string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ref)), "id:")
}

func isIDRef(s string) bool { return idRefRe.MatchString(normalizeIDRef(s)) }

const maxListedIDs = 10

// idAmbiguous 是「前缀对上不止一条」：带着全部候选，调用方列出来让人挑。仍然 errors.Is(err, errAmbiguous)。
type idAmbiguous struct{ cands []string }

func (e *idAmbiguous) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "这个 ID 开头对上了 %d 条，什么都没做。请多写几位，从下面挑一条。 / That ID prefix matches %d records; nothing was done. Give more characters, picking from below.", len(e.cands), len(e.cands))
	for _, id := range e.cands[:min(len(e.cands), maxListedIDs)] {
		b.WriteString("\n  " + id)
	}
	if len(e.cands) > maxListedIDs {
		fmt.Fprintf(&b, "\n  …另外还有 %d 条 / and %d more", len(e.cands)-maxListedIDs, len(e.cands)-maxListedIDs)
	}
	return b.String()
}

func (e *idAmbiguous) Is(target error) bool { return target == errAmbiguous }

// resolveIDPrefix 在 ids 里找 ref 对应的唯一完整 ID。完整 ID 必须原样存在；前缀必须恰好对上一条。
// 形状不对（不是 8 到 64 位十六进制）、没有对上、对上不止一条，都不返回 ID。
func resolveIDPrefix(ids []string, ref string) (string, error) {
	ref = normalizeIDRef(ref)
	if !idRefRe.MatchString(ref) {
		return "", errUnknown
	}
	var cands []string
	for _, id := range ids {
		if strings.HasPrefix(id, ref) && !slices.Contains(cands, id) {
			cands = append(cands, id)
		}
	}
	slices.Sort(cands)
	switch len(cands) {
	case 0:
		return "", errUnknown
	case 1:
		return cands[0], nil
	}
	return "", &idAmbiguous{cands}
}

func rowIDs(rows []record) []string {
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r["id"]
	}
	return ids
}

// textHead 是原文开头最多 n 个字，控制字符和换行变成空格，只给确认「是不是这一条」用。
func textHead(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(termSafe(s, false)), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
