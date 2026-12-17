//go:build !windows

package kernel

import "os"

func renameFile(from, to string) error {
	return os.Rename(from, to)
}
