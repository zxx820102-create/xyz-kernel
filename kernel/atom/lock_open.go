//go:build !windows

package atom

import "os"

// openLockFile opens (creating if needed) the log for locking. On Windows the handle needs a share mode
// that os.OpenFile does not give, see lock_windows.go.
func openLockFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
}
