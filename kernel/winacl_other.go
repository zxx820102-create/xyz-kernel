//go:build !windows

package kernel

// POSIX：模式位（0600/0700）已经限制了别的用户，无 ACL 层。
func platformACLBackend() ACLBackend { return ACLBackend{} }
