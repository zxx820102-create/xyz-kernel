//go:build !darwin && !linux && !windows

package main

import "os"

func terminal(*os.File) bool { return false }
