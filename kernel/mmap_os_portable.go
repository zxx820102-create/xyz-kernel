//go:build !unix

package kernel

import (
	"io"
	"os"
)

// mapFileReadOnly provides a zero-dependency portable fallback on Windows while preserving
// identical binary format, Bloom acceleration, and SHA-256 tamper verification.
func mapFileReadOnly(f *os.File, size int) ([]byte, bool, error) {
	buf := make([]byte, size)
	if _, err := io.ReadFull(f, buf); err != nil {
		return nil, false, err
	}
	return buf, false, nil
}

func unmapFileReadOnly(data []byte, isMapped bool) error {
	return nil
}
