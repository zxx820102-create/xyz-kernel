package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// pack-private / verify-private: seal a verified .xyz capsule inside AES-256-GCM (XYZE container)
// and read it back. The key is the node's EXISTING healing.key, read with readHealingKey (regular
// 32-byte file, owner-only permissions). These commands never create a key and never touch the trusted root.

// splitKeyDirFlag pulls "--key-dir <dir>" out of args; default is the Healing Portal data dir.
func splitKeyDirFlag(args []string) (rest []string, keyDir string, err error) {
	for i := 0; i < len(args); i++ {
		if args[i] == "--key-dir" {
			if i+1 >= len(args) {
				return nil, "", errors.New("--key-dir needs a directory")
			}
			keyDir = args[i+1]
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	if keyDir == "" {
		keyDir, err = healDataDir()
	}
	return rest, keyDir, err
}

// existingHealingKey reads <dir>/healing.key and fails (never creates) when it is missing.
func existingHealingKey(dir string) ([32]byte, error) {
	path := filepath.Join(dir, "healing.key")
	if _, err := os.Lstat(path); err != nil {
		return [32]byte{}, fmt.Errorf("no healing.key in %s (this command never creates a key): %w", dir, err)
	}
	return readHealingKey(path)
}

func runPackPrivate(args []string, out io.Writer) error {
	args, keyDir, err := splitKeyDirFlag(args)
	if err != nil {
		return err
	}
	if len(args) < 4 {
		return errors.New("usage: xyz-hyper pack-private <in.xyz> <out.xyze> [--key-dir <dir>]")
	}
	in, dst := args[2], args[3]
	if filepath.Clean(in) == filepath.Clean(dst) {
		return errors.New("refusing to overwrite the input capsule")
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("refusing to overwrite existing %s", dst)
	}
	// Preserve the CLI's refusal of pre-existing legacy stage files, even though
	// the kernel now builds the unsealed capsule entirely in memory.
	if _, err := os.Lstat(dst + ".stage"); err == nil {
		return fmt.Errorf("refusing to overwrite existing %s", dst+".stage")
	}
	key, err := existingHealingKey(keyDir)
	if err != nil {
		return err
	}
	_, store, layers, err := core.ImportAndVerifyCapsule(in)
	if err != nil {
		return err
	}
	all := make([]*core.CoWLayer, 0, len(layers))
	for _, l := range layers {
		all = append(all, l)
	}
	root, err := core.ExportPrivateEncryptedXYZ(dst, key, all, store)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "PACKED PRIVATE .XYZE: %s | branches=%d | root=%s (AES-256-GCM sealed)\n", dst, len(all), root[:16])
	return nil
}

func runVerifyPrivate(args []string, out io.Writer) error {
	args, keyDir, err := splitKeyDirFlag(args)
	if err != nil {
		return err
	}
	if len(args) < 3 {
		return errors.New("usage: xyz-hyper verify-private <file.xyze> [--key-dir <dir>]")
	}
	key, err := existingHealingKey(keyDir)
	if err != nil {
		return err
	}
	capObj, err := core.ImportPrivateEncryptedXYZ(args[2], key)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "VERIFIED PRIVATE .XYZE: %s | branches=%d | blobs=%d | root=%s (OK)\n",
		args[2], capObj.BranchCount, capObj.BlobCount, capObj.RootMerkleHex[:16])
	return nil
}

func cmdPackPrivate(args []string) {
	if err := runPackPrivate(args, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "PACK-PRIVATE FAILED: %v\n", err)
		os.Exit(1)
	}
}

func cmdVerifyPrivate(args []string) {
	if err := runVerifyPrivate(args, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "VERIFY-PRIVATE FAILED: %v\n", err)
		os.Exit(1)
	}
}
