package atom

import (
	"path/filepath"
	"sync"
)

var procLocks sync.Map // path -> *sync.Mutex

// lockProcess serializes appenders to the same path inside one process.
func lockProcess(path string) func() {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	m, _ := procLocks.LoadOrStore(path, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
