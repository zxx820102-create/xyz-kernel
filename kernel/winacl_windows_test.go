//go:build windows

package kernel

import (
	"os"
	"path/filepath"
	"testing"
)

// 真 Windows 上的往返：先把 DACL 放宽到 Everyone，必须被查出来；收紧后必须干净，且属主仍能读写。
func TestWindowsACLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "secret")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := winSetSDDL(p, "D:(A;;FA;;;WD)"); err != nil {
		t.Fatal(err)
	}
	probs, err := PrivateFileProblems(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(probs) == 0 {
		t.Fatal("DACL 里有 Everyone，必须被查出来")
	}
	SecurePrivateFile(p)
	probs, err = PrivateFileProblems(p)
	if err != nil || len(probs) != 0 {
		t.Fatalf("收紧后应干净：probs=%v err=%v", probs, err)
	}
	if err := os.WriteFile(p, []byte("y"), 0o600); err != nil {
		t.Fatalf("属主收紧后仍应能写：%v", err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "y" {
		t.Fatalf("属主收紧后仍应能读：%q %v", b, err)
	}
}

func TestWindowsACLPrivateDirAndAtomicWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	if err := MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	if probs, err := PrivateFileProblems(dir); err != nil || len(probs) != 0 {
		t.Fatalf("新建的私有目录应干净：%v %v", probs, err)
	}
	inner := filepath.Join(dir, "inner.txt")
	if err := os.WriteFile(inner, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if probs, err := PrivateFileProblems(inner); err != nil || len(probs) != 0 {
		t.Fatalf("私有目录里的新文件应继承成干净：%v %v", probs, err)
	}
	st := filepath.Join(dir, "state.json")
	if err := atomicWriteFile(st, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if probs, err := PrivateFileProblems(st); err != nil || len(probs) != 0 {
		t.Fatalf("原子写出的 0600 文件应干净（ACL 随改名保留）：%v %v", probs, err)
	}
	if err := atomicWriteFile(st, []byte("{\"a\":1}"), 0o600); err != nil {
		t.Fatalf("覆盖已有私有文件应成功：%v", err)
	}
	if probs, err := PrivateFileProblems(st); err != nil || len(probs) != 0 {
		t.Fatalf("覆盖后仍应干净：%v %v", probs, err)
	}
}
