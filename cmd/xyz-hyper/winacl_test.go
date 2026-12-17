package main

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// WINACL（cmd 侧）：口令、愈合钥匙在 Windows 上要靠 ACL；这里用可替换的 ACL 层在任何平台证明接线。

const (
	cmdUserSID   = "S-1-5-21-111-222-333-1001"
	cmdSDDLLoose = "O:" + cmdUserSID + "D:(A;;FA;;;" + cmdUserSID + ")(A;ID;0x1200a9;;;BU)"
)

type cmdACLCall struct {
	path  string
	isDir bool
}

type cmdFakeACL struct {
	mu         sync.Mutex
	restricted []cmdACLCall
	inspected  []string
	warns      []string
}

func newCmdFakeACL(t *testing.T, sddl string) *cmdFakeACL {
	t.Helper()
	f := &cmdFakeACL{}
	restore := core.SetACLBackend(core.ACLBackend{
		Restrict: func(p string, isDir bool) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.restricted = append(f.restricted, cmdACLCall{p, isDir})
			return nil
		},
		Inspect: func(p string) (string, string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.inspected = append(f.inspected, p)
			return sddl, cmdUserSID, nil
		},
		Warn: func(m string) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.warns = append(f.warns, m)
		},
	})
	t.Cleanup(restore)
	return f
}

func (f *cmdFakeACL) restrictedBase(name string, isDir bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.restricted {
		if c.isDir == isDir && filepath.Base(c.path) == name {
			return true
		}
	}
	return false
}

func (f *cmdFakeACL) warned(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, w := range f.warns {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func TestHealingKeyAclWriteAndRead(t *testing.T) {
	f := newCmdFakeACL(t, cmdSDDLLoose)
	dir := filepath.Join(t.TempDir(), "heal")
	if _, err := localHealingKey(dir); err != nil {
		t.Fatal(err)
	}
	if !f.restrictedBase("heal", true) || !f.restrictedBase("healing.key", false) {
		t.Fatalf("新建的钥匙目录与钥匙文件都必须收紧，实际 %v", f.restricted)
	}
	f.warns = nil
	if _, err := localHealingKey(dir); err != nil {
		t.Fatal(err)
	}
	if !f.warned("healing.key") {
		t.Fatalf("读钥匙时 ACL 过宽必须报警（不拒启），warns=%v", f.warns)
	}
}

func TestTokenFileAclWrite(t *testing.T) {
	f := newCmdFakeACL(t, cmdSDDLLoose)
	dir := filepath.Join(t.TempDir(), "tok")
	p, err := writeTokenFile(dir, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if !f.restrictedBase("tok", true) {
		t.Fatalf("新建的口令目录必须收紧，实际 %v", f.restricted)
	}
	n := 0
	for _, c := range f.restricted {
		if !c.isDir && filepath.Dir(c.path) == dir {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("口令文件（原子写的临时文件，随改名保留 ACL）必须收紧一次，实际 %v（落盘 %s）", f.restricted, p)
	}
}
