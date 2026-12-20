//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package main

// Other platforms only serialize appends inside one process (mcpAuditMu).
func lockMCPAudit(string) (func(), error) {
	return func() {}, nil
}
