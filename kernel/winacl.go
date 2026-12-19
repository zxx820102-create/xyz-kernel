package kernel

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// WINACL：Windows 上 0600/0700 只是一个“只读位”，并不限制别的用户。私有文件（口令、私钥、
// 导出件、状态）在 Windows 上要靠 ACL 才真正“只有当前用户能读”。
//
// 做法（只用标准库 syscall，0 外部依赖，不调 icacls 等外部程序）：
//   - 写：新建私有文件/目录后立刻把 DACL 换成“受保护、只含当前用户”（SecurePrivateFile / MkdirPrivate）。
//   - 读：读私有文件前检查 DACL；若还有别的主体可访问，向 stderr 报警（WarnLoosePrivateFile）。
//
// 失败不拒启：FAT/exFAT/网络盘等没有 ACL 的卷设不了 DACL，若这里硬失败会让这些用户根本起不来；
// 所以设不上或查出过宽都只报警、继续运行，由用户自己决定。POSIX 上这些函数什么也不做（模式位已经管用）。

// ACLBackend 是平台 ACL 层；测试可整体替换。
type ACLBackend struct {
	// Restrict 把 path（文件或目录）的 DACL 换成“受保护、只许当前用户”。
	Restrict func(path string, isDir bool) error
	// Inspect 返回 path 的安全描述符（SDDL 文本，含属主与 DACL）和当前用户的 SID 文本。
	// 返回 ("", "", nil) 表示这个平台没有 ACL 层（POSIX），无需检查。
	Inspect func(path string) (sddl, userSID string, err error)
	// Warn 输出一条警告；nil 则写 stderr。
	Warn func(msg string)
}

var (
	aclMu      sync.RWMutex
	aclBackend ACLBackend
	aclWarned  sync.Map // 同一进程内同一条警告只报一次
)

func init() {
	_ = SetACLBackend(platformACLBackend())
}

// SetACLBackend 替换平台 ACL 层，返回还原函数。
func SetACLBackend(b ACLBackend) (restore func()) {
	aclMu.Lock()
	old := aclBackend
	aclBackend = b
	aclMu.Unlock()
	aclWarned = sync.Map{}
	return func() {
		aclMu.Lock()
		aclBackend = old
		aclMu.Unlock()
	}
}

func currentACLBackend() ACLBackend {
	aclMu.RLock()
	defer aclMu.RUnlock()
	return aclBackend
}

func aclWarn(msg string) {
	if _, dup := aclWarned.LoadOrStore(msg, true); dup {
		return
	}
	if w := currentACLBackend().Warn; w != nil {
		w(msg)
		return
	}
	fmt.Fprintln(os.Stderr, "警告："+msg)
}

// SecurePrivateFile 把刚建好的私有文件在 Windows 上收紧到“只有当前用户”。不存在则跳过；
// 符号链接/重解析点不跟随（改的是链接指向的别处，不是我们建的文件），只报警。失败只报警。
func SecurePrivateFile(path string) { securePrivate(path, false) }

func securePrivate(path string, isDir bool) {
	b := currentACLBackend()
	if b.Restrict == nil {
		return
	}
	fi, err := os.Lstat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			aclWarn(fmt.Sprintf("无法收紧 %s 的访问权限：%v", path, err))
		}
		return
	}
	if fi.Mode()&os.ModeSymlink != 0 || fi.Mode()&os.ModeIrregular != 0 {
		aclWarn(fmt.Sprintf("%s 是链接，未改它的访问权限", path))
		return
	}
	if err := b.Restrict(path, isDir); err != nil {
		aclWarn(fmt.Sprintf("无法把 %s 设为只有当前用户可访问（继续运行）：%v", path, err))
	}
}

// MkdirPrivate 等于 os.MkdirAll(dir, 0o700)；只有这次调用新建了 dir 本身时，才在 Windows 上把它收紧到
// “只有当前用户”（子文件继承）。已存在的目录归用户所有，不替他改。
func MkdirPrivate(dir string) error {
	_, statErr := os.Lstat(dir)
	existed := statErr == nil
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if !existed {
		securePrivate(dir, true)
	}
	return nil
}

// MkdirPrivateExclusive creates one private directory and rejects any existing
// path. Use it when reusing a directory could overwrite another writer's work.
func MkdirPrivateExclusive(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	securePrivate(dir, true)
	return nil
}

// PrivateFileProblems 返回 path 在 Windows 上“别的主体也能访问”的原因；空表示干净或平台无 ACL 层。
func PrivateFileProblems(path string) ([]string, error) {
	b := currentACLBackend()
	if b.Inspect == nil {
		return nil, nil
	}
	sddl, sid, err := b.Inspect(path)
	if err != nil {
		return nil, err
	}
	if sddl == "" {
		return nil, nil
	}
	return aclLooseReasons(sddl, sid), nil
}

// WarnLoosePrivateFile 读私有文件前调用：访问权限过宽或查不出来都只报警，不拒绝。
func WarnLoosePrivateFile(path string) {
	probs, err := PrivateFileProblems(path)
	if err != nil {
		aclWarn(fmt.Sprintf("无法检查 %s 的访问权限：%v", path, err))
		return
	}
	if len(probs) > 0 {
		aclWarn(fmt.Sprintf("私有文件 %s 的访问权限过宽：%s。请只留当前用户（Windows 资源管理器 属性→安全）", path, strings.Join(probs, "；")))
	}
}
