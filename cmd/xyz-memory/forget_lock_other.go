//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !windows

package main

import (
	"errors"
	"os"
)

func lockForget(string) (*os.File, error) {
	return nil, errors.New("this platform does not support a crash-safe vault lock")
}
