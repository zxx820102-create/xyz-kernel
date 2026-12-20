//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package atom

// lockLog on platforms without a file lock (e.g. js/wasm) serializes writers inside this process only.
func lockLog(path string) (func(), error) { return lockProcess(path), nil }
