package main

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// Concurrent initializers must never replace an existing key. A second
// process that sees a short write fails closed and can retry on startup.
var healingKeyMu sync.Mutex

func localHealingKey(dir string) ([32]byte, error) {
	healingKeyMu.Lock()
	defer healingKeyMu.Unlock()
	var key [32]byte
	if err := core.MkdirPrivate(dir); err != nil { // WINACL：新建则在 Windows 上收紧到只有当前用户
		return key, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return key, err
	}
	if !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0022 != 0) {
		return key, fmt.Errorf("unsafe healing data directory")
	}
	path := filepath.Join(dir, "healing.key")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return readHealingKey(path)
	}
	if err != nil {
		return key, err
	}
	core.SecurePrivateFile(path) // WINACL：钥匙写入前先收紧 ACL
	if _, err = rand.Read(key[:]); err == nil {
		_, err = f.Write(key[:])
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return key, err
}

func readHealingKey(path string) ([32]byte, error) {
	var key [32]byte
	info, err := os.Lstat(path)
	if err != nil {
		return key, err
	}
	if info.Mode().IsRegular() && info.Size() != int64(len(key)) {
		return key, fmt.Errorf("healing.key: %w", core.ErrIdentityCorrupt)
	}
	if !info.Mode().IsRegular() ||
		(runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		return key, fmt.Errorf("invalid healing.key: require regular 32-byte file, mode 0600")
	}
	core.WarnLoosePrivateFile(path) // WINACL：Windows 上过宽只报警，不拒启（FAT 等无 ACL 的卷也要能起）
	f, err := os.Open(path)
	if err != nil {
		return key, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return key, fmt.Errorf("healing.key changed during open")
	}
	_, err = io.ReadFull(f, key[:])
	return key, err
}
