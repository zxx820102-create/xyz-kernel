//go:build windows

package main

import (
	"path/filepath"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 真 Windows：口令文件与愈合钥匙落盘后 DACL 必须只剩当前用户（SYSTEM/管理员不算外人）。
func TestWindowsTokenAndHealingKeyAreOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	p, err := writeTokenFile(dir, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if probs, err := core.PrivateFileProblems(p); err != nil || len(probs) != 0 {
		t.Fatalf("口令文件 ACL 应干净：%v %v", probs, err)
	}
	hk := filepath.Join(t.TempDir(), "h")
	if _, err := localHealingKey(hk); err != nil {
		t.Fatal(err)
	}
	if probs, err := core.PrivateFileProblems(filepath.Join(hk, "healing.key")); err != nil || len(probs) != 0 {
		t.Fatalf("healing.key ACL 应干净：%v %v", probs, err)
	}
}
