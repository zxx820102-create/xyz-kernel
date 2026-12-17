package kernel

import (
	"fmt"
	"strings"
)

// aclLooseReasons 解析 SDDL（形如 "O:<属主>G:<组>D:<标志>(ACE)(ACE)S:..."），
// 返回“当前用户以外还有谁能访问”的原因；空表示干净。
//
// 可信主体：当前用户、SYSTEM（SY）、管理员组（BA）、属主权限（OW）——后两者本来就能夺取文件，
// 不报；任何别的“允许”ACE（Everyone、Users、已认证用户、别的账号、条件 ACE、对象 ACE）都算过宽。
// 拒绝 ACE、只继承给子项的 ACE（IO）、权限为空的 ACE 不算。没有 DACL 段 / NULL DACL 等于所有人可访问。
// 纯函数，不依赖平台，所以能在任何系统上测。
func aclLooseReasons(sddl, userSID string) []string {
	trusted := func(sid string) bool {
		sid = strings.ToUpper(strings.TrimSpace(sid))
		switch sid {
		case "SY", "BA", "OW", "S-1-5-18", "S-1-5-32-544":
			return true
		}
		if sid == "LA" && strings.HasSuffix(strings.ToUpper(userSID), "-500") {
			return true
		}
		return userSID != "" && sid == strings.ToUpper(userSID)
	}

	sections, ok := splitSDDL(sddl)
	if !ok {
		return []string{"无法解析安全描述符"}
	}
	var reasons []string
	if owner, has := sections['O']; has && owner != "" && !trusted(owner) {
		reasons = append(reasons, fmt.Sprintf("属主是 %s 而不是当前用户", owner))
	}
	dacl, has := sections['D']
	if !has || strings.HasPrefix(dacl, "NO_ACCESS_CONTROL") {
		return append(reasons, "没有 DACL（所有人可访问）")
	}
	aces := "" // D: 后先是标志（P/AI/AR），再是 ACE 列表
	if i := strings.IndexByte(dacl, '('); i >= 0 {
		aces = dacl[i:]
	}
	list, ok := splitACEs(aces)
	if !ok {
		return append(reasons, "无法解析 DACL")
	}
	for _, ace := range list {
		f := splitACEFields(ace)
		if len(f) < 6 {
			reasons = append(reasons, "无法解析 ACE："+ace)
			continue
		}
		typ, aflags, rights, sid := f[0], f[1], f[2], f[5]
		switch typ {
		case "A", "OA", "XA", "ZA": // 允许类（普通/对象/条件/条件对象）
		default:
			continue // 拒绝、审计等不放行任何人
		}
		if strings.Contains(aflags, "IO") || rights == "" || trusted(sid) {
			continue
		}
		src := "直接"
		if strings.Contains(aflags, "ID") {
			src = "继承"
		}
		reasons = append(reasons, fmt.Sprintf("%s 允许 %s 访问（权限 %s）", src, sid, rights))
	}
	return reasons
}

// splitSDDL 把 SDDL 切成 O/G/D/S 四段（括号内不算分隔符）。
func splitSDDL(s string) (map[byte]string, bool) {
	out := map[byte]string{}
	type mark struct {
		letter byte
		start  int // 内容起点
		at     int // 字母位置
	}
	var marks []mark
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth < 0 {
				return nil, false
			}
		case ':':
			if depth == 0 && i >= 1 {
				switch s[i-1] {
				case 'O', 'G', 'D', 'S':
					marks = append(marks, mark{s[i-1], i + 1, i - 1})
				}
			}
		}
	}
	if depth != 0 || len(marks) == 0 || marks[0].at != 0 {
		return nil, false
	}
	for i, m := range marks {
		end := len(s)
		if i+1 < len(marks) {
			end = marks[i+1].at
		}
		out[m.letter] = s[m.start:end]
	}
	return out, true
}

// splitACEs 把 "(a)(b)(c)" 切成括号内的文本；条件 ACE 里可以再嵌括号。
func splitACEs(s string) ([]string, bool) {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			if depth == 0 {
				start = i + 1
			}
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, false
			}
			if depth == 0 {
				out = append(out, s[start:i])
			}
		default:
			if depth == 0 {
				return nil, false // 括号之间不该有别的字符
			}
		}
	}
	return out, depth == 0
}

// splitACEFields 按分号切 ACE 字段：type;flags;rights;object_guid;inherit_guid;sid[;条件]。
// 第 7 段（条件表达式）里的分号不再切。
func splitACEFields(ace string) []string {
	return strings.SplitN(ace, ";", 7)
}
