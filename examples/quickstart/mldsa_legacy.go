//go:build !go1.27

package main

import (
	"fmt"

	"github.com/zxx820102-create/xyz-kernel/kernel/capsule"
)

func demoOptionalSignature(capsule.Capsule) error {
	fmt.Println("Optional ML-DSA demo skipped (requires Go 1.27 or newer).")
	return nil
}
