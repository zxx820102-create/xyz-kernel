//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package atom

// lockLog on platforms without a file lock (e.g. js/wasm) serializes writers to the same file inside this
// process only.
func lockLog(path string) (func(), error) {
	f, fi, err := openLockTarget(path)
	if err != nil {
		return nil, err
	}
	unlockProc := lockProcess(fi)
	return func() { f.Close(); unlockProc() }, nil
}
