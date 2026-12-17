//go:build !unix

package main

// 非 unix（主要是 Windows）没有 fd 软上限这个概念，连接名额用固定值。
func softFdLimit() (uint64, bool) { return 0, false }
