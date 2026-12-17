package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
)

var blockSeq atomic.Int64

// blockWrites 让 dir 里这些文件名的写盘必然失败，返回“解除”函数（可重复 block/解除）。
//   - POSIX：把目录 chmod 0o555，和原来的造错法完全一样（root 照旧由调用方 Skip）。
//   - Windows：chmod 只管只读位、不挡目录里建文件，所以改成把目标路径事先占成同名目录；
//     WriteFile 往目录上写在 Windows 与 POSIX 都会报错，走的仍是真实的写盘失败路径。
//
// 解除时不删任何东西：占位目录改名挪开、原文件改名放回。
func blockWrites(t *testing.T, dir string, names ...string) (unblock func()) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		undo := func() { _ = os.Chmod(dir, 0o755) }
		t.Cleanup(undo)
		return undo
	}
	type held struct{ name, kept string }
	var hs []held
	for _, n := range names {
		p := filepath.Join(dir, n)
		h := held{name: n}
		if _, err := os.Lstat(p); err == nil { // 已有同名文件：先改名收好，等解除时放回
			h.kept = fmt.Sprintf("%s.held-%d", n, len(hs))
			if err := os.Rename(p, filepath.Join(dir, h.kept)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		hs = append(hs, h)
	}
	done := false
	undo := func() {
		if done {
			return
		}
		done = true
		for _, h := range hs {
			p := filepath.Join(dir, h.name)
			if err := os.Rename(p, fmt.Sprintf("%s.blocked-%d", p, blockSeq.Add(1))); err != nil {
				t.Errorf("解除占位目录失败: %v", err)
			}
			if h.kept != "" {
				if err := os.Rename(filepath.Join(dir, h.kept), p); err != nil {
					t.Errorf("放回原文件失败: %v", err)
				}
			}
		}
	}
	t.Cleanup(undo)
	return undo
}

// warmWriteTargets 是暖应用会写盘的文件名：节点状态、悬赏账、协作账、启动探写文件。
var warmWriteTargets = []string{"care_node_state.json", "bounties.json", "guild_tasks.json", ".write-probe"}

// posixPermOnly 用于“文件权限必须是 0600/0700”这类断言：Windows 的 Go Mode().Perm() 不反映 ACL，
// 只会得到 0666/0777 一类的合成值，断言在那里没有意义；Windows 的权限由 ACL 管，另开卡。
func posixPermOnly() bool { return runtime.GOOS != "windows" }
