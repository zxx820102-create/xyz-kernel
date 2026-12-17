package kernel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

var (
	ErrStateCorrupt    = errors.New("状态文件损坏，请从备份恢复")
	ErrIdentityCorrupt = errors.New("身份文件损坏，请从备份恢复")
)

// AtomicWriteFile exposes the kernel's replacement protocol to the CLI.
// A directory sync error means the new name is visible but durability is uncertain.
func AtomicWriteFile(path string, data []byte, perm fs.FileMode) error {
	return atomicWriteFile(path, data, perm)
}

func atomicWriteFile(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	if perm&0o077 == 0 {
		// WINACL：私有文件在写入内容前先收紧 ACL；改名后 ACL 随文件走。
		SecurePrivateFile(f.Name())
	}
	if err = writeSyncClose(f, data, perm); err == nil {
		err = renameFile(f.Name(), path)
	}
	if err != nil {
		// Only discard our unpublished temporary file, never the destination.
		return errors.Join(err, os.Remove(f.Name()))
	}
	return syncDirectory(dir)
}

// writeSyncClose takes ownership of f, including on failure.
func writeSyncClose(f *os.File, data []byte, perm fs.FileMode) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(perm)
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func syncDirectory(dir string) error {
	// Windows uses write-through at rename time (rename_windows.go).
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// LoadStateJSON returns nil, nil only for a missing file. Decode into a zero
// value so missing fields cannot inherit a fresh node's initialized maps.
func LoadStateJSON[T any](path string, valid func(*T) bool) (*T, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved T
	if json.Unmarshal(raw, &saved) == nil && valid(&saved) {
		return &saved, nil
	}
	backup := path + ".corrupt-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	if err := renameFile(path, backup); err != nil {
		return nil, fmt.Errorf("%w，隔离失败：%w", ErrStateCorrupt, err)
	}
	if err := syncDirectory(filepath.Dir(path)); err != nil {
		return nil, fmt.Errorf("%w，隔离目录同步失败：%w", ErrStateCorrupt, err)
	}
	return nil, fmt.Errorf("%w（已隔离至 %s）", ErrStateCorrupt, backup)
}
