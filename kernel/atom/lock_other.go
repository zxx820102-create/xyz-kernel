//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package atom

import "os"

// lockLogOnce on platforms without a file lock (e.g. js/wasm) serializes writers to the same file inside
// this process only.
func lockLogOnce(path string) (func(), os.FileInfo, error) {
	f, fi, err := openLockTarget(path)
	if err != nil {
		return nil, nil, err
	}
	unlockProc := lockProcess(fi)
	return func() { f.Close(); unlockProc() }, fi, nil
}
