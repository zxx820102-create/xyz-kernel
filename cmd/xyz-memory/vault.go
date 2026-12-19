package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const (
	memoryPath = "memory/records.json"
	maxCapsule = 48 << 20 // one base64-encoded 32 MiB blob plus metadata
)

var (
	errPrivate = errors.New("private file missing, unsafe, unreadable or invalid")
	errPublish = errors.New("cannot publish a new private file, check destination and permissions")
	errSync    = errors.New("new file exists but directory sync failed, verify before proceeding")
)

func restricted(path string) bool {
	problems, err := core.PrivateFileProblems(path)
	return err == nil && len(problems) == 0
}

func writePrivateBytes(path string, data []byte) error {
	return core.AtomicWriteFile(path, data, 0o600)
}

func privateFile(path string, limit int64) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return false
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return false
	}
	return restricted(path)
}

// Require a trusted local directory. Publish a verified private file with
// link(2) so even a competing writer cannot replace an existing destination.
// Filesystems without hard links fail closed. No plaintext JSON touches disk.
func publish(path string, prepare func(string) error) error {
	dir := filepath.Dir(path)
	stage, err := os.MkdirTemp(dir, ".xyz-memory-*")
	if err != nil {
		return errPublish
	}
	defer os.RemoveAll(stage)
	private := filepath.Join(stage, "private")
	if core.MkdirPrivate(private) != nil || !restricted(private) {
		return errPublish
	}
	tmp := filepath.Join(private, "sealed")
	if err = prepare(tmp); err != nil {
		return err
	}
	if os.Link(tmp, path) != nil {
		return errPublish
	}
	return syncVaultDir(dir)
}

func syncVaultDir(dir string) error {
	if runtime.GOOS != "windows" {
		d, err := os.Open(dir)
		if err != nil {
			return errSync
		}
		defer d.Close()
		if d.Sync() != nil {
			return errSync
		}
	}
	return nil
}

func loadKey(path string) ([32]byte, error) {
	var key [32]byte
	if !privateFile(path, 32) {
		return key, errPrivate
	}
	f, err := os.Open(path)
	if err != nil {
		return key, errPrivate
	}
	defer f.Close()
	var buf [33]byte
	n, err := io.ReadFull(f, buf[:])
	if err != io.ErrUnexpectedEOF || n != 32 {
		return key, errPrivate
	}
	copy(key[:], buf[:32])
	if key == ([32]byte{}) {
		return key, errPrivate
	}
	return key, nil
}

func initialize(path string) error {
	return publish(path, func(tmp string) error {
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return errPublish
		}
		if core.AtomicWriteFile(tmp, key[:], 0o600) != nil {
			return errPublish
		}
		got, err := loadKey(tmp)
		if err != nil || got != key {
			return errPublish
		}
		return nil
	})
}

func openMemory(path string, key [32]byte) ([]byte, error) {
	if !privateFile(path, maxCapsule) {
		return nil, errPrivate
	}
	c, err := core.ImportPrivateEncryptedXYZ(path, key)
	if err != nil || c.FormatVersion != "xyz-v2-universal" || c.BlobCount != 1 || len(c.Blobs) != 1 ||
		c.BranchCount != 1 || len(c.Branches) != 1 {
		return nil, errPrivate
	}
	b := c.Branches[0]
	if b.Name != "memory" || b.Author != "local" || b.Parent != "" || len(b.Whiteouts) != 0 || len(b.Overlay) != 1 {
		return nil, errPrivate
	}
	hash := b.Overlay[memoryPath]
	raw, ok := c.Blobs[hash]
	sum := sha256.Sum256(raw)
	if !ok || hex.EncodeToString(sum[:]) != hash {
		return nil, errPrivate
	}
	return raw, nil
}

func seal(path string, key [32]byte, raw []byte) error {
	return publish(path, func(tmp string) error {
		store := core.NewContentBlobStore()
		layer := core.NewBaseCoWLayer("memory", store)
		layer.Author = "local"
		layer.Write(memoryPath, raw)
		if _, err := core.ExportPrivateEncryptedXYZ(tmp, key, []*core.CoWLayer{layer}, store); err != nil {
			return errPublish
		}
		verified, err := openMemory(tmp, key)
		if err != nil || !bytes.Equal(raw, verified) {
			return errPublish
		}
		return nil
	})
}
