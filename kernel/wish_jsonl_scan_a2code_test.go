package kernel

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A2CODE 第 2 件：愿之海两本 JSONL 日志，坏行/读失败不许静默跳过，打开要报错、拒绝启动。
// 只"报出来"：不改、不截、不挪用户磁盘上的日志（修复与截尾归 维护者 定）。

func seedWishDir(t *testing.T) (dir string, key [32]byte) {
	t.Helper()
	dir = t.TempDir()
	sea, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"愿一", "愿二", "愿三"} {
		if _, err := sea.PostWishDurable("v", "t", s, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sea.PostWishDurable("v", "t", "私密的愿", false); err != nil {
		t.Fatal(err)
	}
	if err := sea.Close(); err != nil {
		t.Fatal(err)
	}
	return dir, key
}

func TestA2CodeWishLogsHealthyStillOpen(t *testing.T) {
	dir, key := seedWishDir(t)
	sea, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatalf("好日志不该打开失败：%v", err)
	}
	defer sea.Close()
	if n := len(sea.PublicWishes()); n != 3 {
		t.Errorf("公开愿读回 %d，应为 3", n)
	}
	if n := len(sea.store.privBlobs); n != 1 {
		t.Errorf("私密愿读回 %d，应为 1", n)
	}
}

func TestA2CodePublicLogMiddleBadLineRefusesOpen(t *testing.T) {
	dir, key := seedWishDir(t)
	pub := filepath.Join(dir, "public_wishes.jsonl")
	raw, _ := os.ReadFile(pub)
	for i, c := range raw {
		if c == '\n' {
			raw[i+2] = '#' // 第二行改坏一个字节
			break
		}
	}
	_ = os.WriteFile(pub, raw, 0o644)
	sea, err := OpenDistributedWishSea(dir, &key)
	if err == nil {
		sea.Close()
		t.Fatalf("中间坏行：打开应报错，实际 err=nil，读回 %d 条", len(sea.PublicWishes()))
	}
	if !errors.Is(err, ErrWishLogCorrupt) || !strings.Contains(err.Error(), "第 2 行") {
		t.Errorf("报错应带 ErrWishLogCorrupt 与行号：%v", err)
	}
	after, _ := os.ReadFile(pub)
	if string(after) != string(raw) {
		t.Errorf("拒绝启动时不许改动用户的日志文件")
	}
}

func TestA2CodePublicLogUnterminatedTailRefusesOpen(t *testing.T) {
	dir, key := seedWishDir(t)
	pub := filepath.Join(dir, "public_wishes.jsonl")
	f, _ := os.OpenFile(pub, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`{"id":"abc","wisher_id":"v","tag":"t","descr`) // 崩溃时写了一半
	_ = f.Close()
	before, _ := os.ReadFile(pub)
	sea, err := OpenDistributedWishSea(dir, &key)
	if err == nil {
		sea.Close()
		t.Fatalf("半截尾巴：打开应报错（否则下一次追加会粘在半行后面）")
	}
	if !errors.Is(err, ErrWishLogCorrupt) {
		t.Errorf("应为 ErrWishLogCorrupt：%v", err)
	}
	after, _ := os.ReadFile(pub)
	if string(after) != string(before) {
		t.Errorf("拒绝启动时不许截尾或改动日志")
	}
}

func TestA2CodePrivateLogBadLineRefusesOpen(t *testing.T) {
	dir, key := seedWishDir(t)
	priv := filepath.Join(dir, "store", "private_at_rest.wal")
	raw, _ := os.ReadFile(priv)
	raw[3] = '#'
	_ = os.WriteFile(priv, raw, 0o600)
	sea, err := OpenDistributedWishSea(dir, &key)
	if err == nil {
		sea.Close()
		t.Fatalf("私密日志坏行：打开应报错")
	}
	if !errors.Is(err, ErrWishLogCorrupt) {
		t.Errorf("应为 ErrWishLogCorrupt：%v", err)
	}
}

func TestA2CodePrivateLogBadBase64RefusesOpen(t *testing.T) {
	dir, key := seedWishDir(t)
	priv := filepath.Join(dir, "store", "private_at_rest.wal")
	f, _ := os.OpenFile(priv, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString(`{"k":"priv_wish/x","c":"!!不是base64!!"}` + "\n")
	_ = f.Close()
	sea, err := OpenDistributedWishSea(dir, &key)
	if err == nil {
		sea.Close()
		t.Fatalf("base64 解不开：打开应报错")
	}
}

func TestA2CodeWishLogUnreadableRefusesOpen(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("需要能用权限位挡住读取的非 root 类 Unix 环境")
	}
	for _, rel := range []string{"public_wishes.jsonl", filepath.Join("store", "private_at_rest.wal")} {
		dir, key := seedWishDir(t)
		p := filepath.Join(dir, rel)
		if err := os.Chmod(p, 0o000); err != nil {
			t.Fatal(err)
		}
		sea, err := OpenDistributedWishSea(dir, &key)
		_ = os.Chmod(p, 0o600)
		if err == nil {
			sea.Close()
			t.Errorf("%s 读不了：打开应报错而不是当空库", rel)
		}
	}
}
