package kernel

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// WINACL 反例测试：Windows 上私有文件靠 ACL；这里用可替换的 ACL 层在任何平台上证明
// “写的地方都收紧、读的地方都查并报警”。真 Windows 的往返测试在 winacl_windows_test.go。

const (
	testUserSID  = "S-1-5-21-111-222-333-1001"
	otherUserSID = "S-1-5-21-111-222-333-1002"
)

type aclCall struct {
	path  string
	isDir bool
}

type fakeACL struct {
	mu         sync.Mutex
	restricted []aclCall
	inspected  []string
	warns      []string
	sddl       string // Inspect 返回的 SDDL
	inspectErr error
}

func newFakeACL(t *testing.T, sddl string) *fakeACL {
	t.Helper()
	f := &fakeACL{sddl: sddl}
	restore := SetACLBackend(ACLBackend{
		Restrict: func(path string, isDir bool) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.restricted = append(f.restricted, aclCall{path, isDir})
			return nil
		},
		Inspect: func(path string) (string, string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.inspected = append(f.inspected, path)
			return f.sddl, testUserSID, f.inspectErr
		},
		Warn: func(msg string) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.warns = append(f.warns, msg)
		},
	})
	t.Cleanup(restore)
	return f
}

func (f *fakeACL) restrictedBase(name string, isDir bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.restricted {
		if c.isDir == isDir && filepath.Base(c.path) == name {
			return true
		}
	}
	return false
}

func (f *fakeACL) warned(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, w := range f.warns {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func (f *fakeACL) inspectedBase(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.inspected {
		if filepath.Base(p) == name {
			return true
		}
	}
	return false
}

var (
	sddlClean = "O:" + testUserSID + "D:P(A;;FA;;;" + testUserSID + ")"
	sddlLoose = "O:" + testUserSID + "D:(A;;FA;;;" + testUserSID + ")(A;ID;0x1200a9;;;BU)"
)

func TestACLLooseReasons(t *testing.T) {
	cases := []struct {
		name  string
		sddl  string
		loose bool
	}{
		{"只有当前用户", sddlClean, false},
		{"当前用户加 SYSTEM 与管理员", "O:" + testUserSID + "D:P(A;;FA;;;" + testUserSID + ")(A;;FA;;;SY)(A;;FA;;;BA)", false},
		{"属主是管理员组", "O:BAD:P(A;;FA;;;" + testUserSID + ")", false},
		{"Everyone 可读", "O:" + testUserSID + "D:P(A;;FR;;;WD)", true},
		{"继承来的 Users 可读", sddlLoose, true},
		{"已认证用户", "O:" + testUserSID + "D:(A;;FR;;;AU)", true},
		{"别的用户的 SID", "O:" + testUserSID + "D:P(A;;FR;;;" + otherUserSID + ")", true},
		{"属主不是当前用户", "O:" + otherUserSID + "D:P(A;;FA;;;" + testUserSID + ")", true},
		{"空 DACL 无人可访问", "O:" + testUserSID + "D:P", false},
		{"空 DACL 加 SACL 段", "O:" + testUserSID + "D:PS:(AU;SA;FA;;;WD)", false},
		{"NULL DACL 等于所有人", "O:" + testUserSID + "D:NO_ACCESS_CONTROL", true},
		{"没有 DACL 段等于所有人", "O:" + testUserSID + "G:SY", true},
		{"对 Everyone 的拒绝不算", "O:" + testUserSID + "D:P(D;;FA;;;WD)(A;;FA;;;" + testUserSID + ")", false},
		{"只继承给子项的 ACE 不算", "O:" + testUserSID + "D:P(A;OICIIO;GR;;;BU)(A;;FA;;;" + testUserSID + ")", false},
		{"带条件的允许 ACE", "O:" + testUserSID + "D:P(XA;;FR;;;WD;(@User.dept==\"x\"))", true},
		{"权限为空的 ACE 不算", "O:" + testUserSID + "D:P(A;;;;;WD)", false},
		{"对象 ACE", "O:" + testUserSID + "D:P(OA;;CR;00299570-246d-11d0-a768-00aa006e0529;;WD)", true},
		{"无法解析", "垃圾", true},
	}
	for _, c := range cases {
		got := aclLooseReasons(c.sddl, testUserSID)
		if (len(got) > 0) != c.loose {
			t.Errorf("%s：SDDL=%q 期望过宽=%v，得到 %v", c.name, c.sddl, c.loose, got)
		}
	}
}

func TestAtomicWritePrivateGetsRestricted(t *testing.T) {
	f := newFakeACL(t, sddlClean)
	dir := t.TempDir()
	if err := atomicWriteFile(filepath.Join(dir, "secret.json"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if len(f.restricted) != 1 || f.restricted[0].isDir || filepath.Dir(f.restricted[0].path) != dir {
		t.Fatalf("0600 的原子写必须收紧刚建的临时文件（改名后 ACL 随文件），实际 %v", f.restricted)
	}
	f.restricted = nil
	if err := atomicWriteFile(filepath.Join(dir, "public.json"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(f.restricted) != 0 {
		t.Fatalf("0644 的文件不该动 ACL，实际 %v", f.restricted)
	}
}

func TestMkdirPrivateExclusive(t *testing.T) {
	f := newFakeACL(t, sddlClean)
	dir := filepath.Join(t.TempDir(), ".xyz-forget")
	if err := MkdirPrivateExclusive(dir); err != nil {
		t.Fatal(err)
	}
	if !f.restrictedBase(".xyz-forget", true) {
		t.Fatal("new staging directory did not receive its private ACL")
	}
	if err := MkdirPrivateExclusive(dir); !os.IsExist(err) || len(f.restricted) != 1 {
		t.Fatalf("must reject an existing directory without changing its ACL: %v, %v", err, f.restricted)
	}
}

func TestMkdirPrivateOnlyTightensWhatItCreated(t *testing.T) {
	f := newFakeACL(t, sddlClean)
	existing := t.TempDir()
	if err := MkdirPrivate(existing); err != nil {
		t.Fatal(err)
	}
	if len(f.restricted) != 0 {
		t.Fatalf("已存在的目录归用户，不该替他改，实际 %v", f.restricted)
	}
	fresh := filepath.Join(existing, "a", "b")
	if err := MkdirPrivate(fresh); err != nil {
		t.Fatal(err)
	}
	if !f.restrictedBase("b", true) {
		t.Fatalf("新建的目录必须收紧，实际 %v", f.restricted)
	}
}

func TestSecurePrivateFileSkipsLinksAndMissing(t *testing.T) {
	f := newFakeACL(t, sddlClean)
	dir := t.TempDir()
	SecurePrivateFile(filepath.Join(dir, "missing"))
	if len(f.restricted) != 0 || len(f.warns) != 0 {
		t.Fatalf("不存在的文件应静默跳过，restricted=%v warns=%v", f.restricted, f.warns)
	}
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("建不了符号链接：", err)
	}
	SecurePrivateFile(link)
	if len(f.restricted) != 0 || !f.warned("链接") {
		t.Fatalf("链接不能被跟随改 ACL，只报警：restricted=%v warns=%v", f.restricted, f.warns)
	}
}

func TestWarnLoosePrivateFile(t *testing.T) {
	f := newFakeACL(t, sddlLoose)
	p := filepath.Join(t.TempDir(), "k")
	WarnLoosePrivateFile(p)
	if !f.warned("过宽") {
		t.Fatalf("过宽的 DACL 必须报警，warns=%v", f.warns)
	}
	f2 := newFakeACL(t, sddlClean)
	WarnLoosePrivateFile(p)
	if len(f2.warns) != 0 {
		t.Fatalf("干净的 DACL 不该报警，warns=%v", f2.warns)
	}
	f3 := newFakeACL(t, "")
	f3.inspectErr = os.ErrPermission
	WarnLoosePrivateFile(p)
	if !f3.warned("无法检查") {
		t.Fatalf("查不出来也要报警，warns=%v", f3.warns)
	}
}

func TestCareNodeIdentityAclWriteAndRead(t *testing.T) {
	f := newFakeACL(t, sddlLoose)
	dir := filepath.Join(t.TempDir(), "node")
	if _, err := OpenP2PCareNode(dir, "a"); err != nil {
		t.Fatal(err)
	}
	if !f.restrictedBase("node", true) {
		t.Fatalf("新建的数据目录必须收紧，实际 %v", f.restricted)
	}
	if !f.restrictedBase("node_identity.key", false) {
		t.Fatalf("新生成的私钥文件必须收紧，实际 %v", f.restricted)
	}
	f.warns = nil
	if _, err := OpenP2PCareNode(dir, "a"); err != nil {
		t.Fatal(err)
	}
	if !f.inspectedBase("node_identity.key") || !f.warned("node_identity.key") {
		t.Fatalf("读私钥前必须检查 ACL 并在过宽时报警：inspected=%v warns=%v", f.inspected, f.warns)
	}
}

func TestUnifiedStorePrivateLogAclWriteAndRead(t *testing.T) {
	f := newFakeACL(t, sddlLoose)
	dir := filepath.Join(t.TempDir(), "u")
	key := [32]byte{1}
	u, err := OpenUnifiedUltimateStore(dir, 2, &key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.PutPrivate("k1", []byte("secret")); err != nil {
		t.Fatal(err)
	}
	if !f.restrictedBase("private_at_rest.wal", false) {
		t.Fatalf("私有密文日志新建时必须收紧，实际 %v", f.restricted)
	}
	f.restricted, f.warns = nil, nil
	if _, err := u.PutPrivate("k2", []byte("secret2")); err != nil {
		t.Fatal(err)
	}
	if len(f.restricted) != 0 {
		t.Fatalf("追加写已有文件不必重设 ACL，实际 %v", f.restricted)
	}
	if _, err := OpenUnifiedUltimateStore(dir, 2, &key); err != nil {
		t.Fatal(err)
	}
	if !f.inspectedBase("private_at_rest.wal") || !f.warned("private_at_rest.wal") {
		t.Fatalf("重新打开读私有日志前必须检查 ACL：inspected=%v warns=%v", f.inspected, f.warns)
	}
}

// 棘轮：任何新写 0600/0400/0700 的源文件，都必须经过 ACL 收口（或在白名单里写明理由）。
// 防止以后有人新增一处“私有文件”却忘了 Windows。
func TestPrivateWriteSitesAreAclCovered(t *testing.T) {
	permRe := regexp.MustCompile(`\b0o?[467]00\b`)
	coverRe := regexp.MustCompile(`SecurePrivateFile|MkdirPrivate|securePrivate|atomicWriteFile|AtomicWriteFile|WarnLoosePrivateFile`)
	allow := map[string]string{
		"online_pareto_tuner.go": "性能探测用的临时探针文件，不含口令/密钥",
		"main.go":                "只有注释提到 0600，实际写盘走 writeTokenFile / AtomicWriteFile",
		"winacl_other.go":        "只有注释提到 0600/0700",
		"mcp_audit_lock_unix.go": "空锁文件，什么都不写，只用来 flock；只在 unix 编译，Windows 走 mcp_audit_lock_windows.go",
	}
	for _, root := range []string{".", filepath.Join("..", "cmd", "xyz-hyper"), filepath.Join("..", "cmd", "xyz-memory")} {
		ents, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(root, n))
			if err != nil {
				t.Fatal(err)
			}
			src := string(raw)
			if !permRe.MatchString(src) || coverRe.MatchString(src) {
				continue
			}
			if _, ok := allow[n]; ok {
				continue
			}
			t.Errorf("%s 里有 0600/0400/0700 私有写盘，但没经过 ACL 收口（SecurePrivateFile/MkdirPrivate/atomicWriteFile）；确属无需的请加进白名单并写理由", filepath.Join(root, n))
		}
	}
}
