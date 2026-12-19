package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

var errBadShare = errors.New("invalid or duplicate 2-of-3 recovery share")

// gfMul multiplies two bytes in GF(2^8) with AES irreducible polynomial x^8+x^4+x^3+x+1 (0x11b).
func gfMul(a, b byte) byte {
	var p byte
	for i := 0; i < 8; i++ {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1b
		}
		b >>= 1
	}
	return p
}

// gfInv computes the multiplicative inverse of a nonzero byte in GF(2^8) via a^254.
func gfInv(a byte) byte {
	var res byte = 1
	base := a
	exp := 254
	for exp > 0 {
		if exp&1 != 0 {
			res = gfMul(res, base)
		}
		base = gfMul(base, base)
		exp >>= 1
	}
	return res
}

// splitKey2Of3 splits a 32-byte key into 3 GF(256) Shamir shares where ANY 2 recover the key
// and any single share reveals zero information about the key.
func splitKey2Of3(key [32]byte) ([3]string, error) {
	var slope [32]byte
	if _, err := rand.Read(slope[:]); err != nil {
		return [3]string{}, err
	}
	var out [3]string
	for idx := byte(1); idx <= 3; idx++ {
		var y [32]byte
		for i := 0; i < 32; i++ {
			y[i] = key[i] ^ gfMul(slope[i], idx)
		}
		out[idx-1] = fmt.Sprintf("%d-%s", idx, hex.EncodeToString(y[:]))
	}
	return out, nil
}

func parseShare(s string) (byte, [32]byte, error) {
	var y [32]byte
	parts := strings.SplitN(strings.TrimSpace(s), "-", 2)
	if len(parts) != 2 {
		return 0, y, errBadShare
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil || n < 1 || n > 3 {
		return 0, y, errBadShare
	}
	raw, err := hex.DecodeString(parts[1])
	if err != nil || len(raw) != 32 {
		return 0, y, errBadShare
	}
	copy(y[:], raw)
	return byte(n), y, nil
}

// recoverKey2Of3 reconstructs the exact 32-byte key from any 2 distinct shares.
func recoverKey2Of3(shareA, shareB string) ([32]byte, error) {
	var key [32]byte
	x1, y1, err := parseShare(shareA)
	if err != nil {
		return key, err
	}
	x2, y2, err := parseShare(shareB)
	if err != nil || x1 == x2 {
		return key, errBadShare
	}
	invDiff := gfInv(x1 ^ x2)
	l1 := gfMul(x2, invDiff)
	l2 := gfMul(x1, invDiff)
	for i := 0; i < 32; i++ {
		key[i] = gfMul(y1[i], l1) ^ gfMul(y2[i], l2)
	}
	return key, nil
}

func writeRecoveredKey(path string, key [32]byte) error {
	return publish(path, func(tmp string) error {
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

func defaultMemoryDir() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "xyz-memory"), nil
}

func prepareStartPaths(baseDir string) (keyPath, vaultDir string, err error) {
	if baseDir == "" {
		baseDir, err = defaultMemoryDir()
		if err != nil {
			return "", "", err
		}
	}
	if err := core.MkdirPrivate(baseDir); err != nil {
		return "", "", errPublish
	}
	keyPath = filepath.Join(baseDir, "owner.key")
	vaultDir = filepath.Join(baseDir, "vault")
	if err := core.MkdirPrivate(vaultDir); err != nil {
		return "", "", errPublish
	}
	if _, statErr := os.Lstat(keyPath); os.IsNotExist(statErr) {
		if err := initialize(keyPath); err != nil {
			return "", "", err
		}
	}
	return keyPath, vaultDir, nil
}

func runKeySplit(key [32]byte, out io.Writer) error {
	shares, err := splitKey2Of3(key)
	if err != nil {
		return err
	}
	for i, sh := range shares {
		if _, err := fmt.Fprintf(out, "share-%d: %s\n", i+1, sh); err != nil {
			return err
		}
	}
	return nil
}
