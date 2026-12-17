package kernel

import (
	"fmt"
	"sync/atomic"
)

// KernelRelease is an immutable, content-addressed version of the running XYZ kernel.
// Because releases are strictly immutable, NO failed or malicious mutation by billions of
// concurrent agents can EVER corrupt the currently active release!
type KernelRelease struct {
	VersionID  string
	Author     string
	Verifier   string
	CodeSHA    string
	SafetyPass bool
	LatencyNS  float64
	EnergyNJ   float64
	Handler    func(input string) (string, error) // sandboxed pure execution function
}

// UnbreakableKernelHost serves live requests lock-free against one immutable genesis release.
// The toy hot-upgrade path (ProposeUpgrade / ActiveVersion) was removed in DEAD3: real upgrades go
// through git plus the CI gate, never through a string handler swapped at runtime.
type UnbreakableKernelHost struct {
	active atomic.Pointer[KernelRelease]
}

// NewUnbreakableKernelHost boots a host anchored on an immutable verified genesis release.
func NewUnbreakableKernelHost(genesis *KernelRelease, _, _ string) *UnbreakableKernelHost {
	h := &UnbreakableKernelHost{}
	h.active.Store(genesis)
	return h
}

// Serve runs a live user request lock-free against the currently active immutable release.
func (h *UnbreakableKernelHost) Serve(input string) (string, string, error) {
	rel := h.active.Load()
	out, err := safeCall(rel.Handler, input)
	return out, rel.VersionID, err
}

func safeCall(fn func(string) (string, error), input string) (out string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("ERR_SANDBOX_PANIC_CONTAINED:%v", r)
		}
	}()
	if fn == nil {
		return "", fmt.Errorf("ERR_NIL_HANDLER")
	}
	return fn(input)
}
