package kernel

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The caller holds the log's writer lock until the index and log agree.
// Undo a rejected append before the next writer or a cold replay can see it.
func appendWishRecord(path string, data []byte, perm os.FileMode, index func() error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, perm)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCarePersist, err)
	}
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCarePersist, errors.Join(err, f.Close()))
	}
	err = writeRecord(f, append(data, '\n'))
	if err == nil && info.Size() == 0 {
		err = syncDirectory(filepath.Dir(path))
	}
	if err == nil && index != nil {
		err = index()
	}
	if err == nil {
		return nil
	}
	if info.Mode().IsRegular() {
		// Sync/Close errors can arrive after the entire line became readable.
		err = errors.Join(err, undoWishAppend(path, info.Size()))
	}
	return fmt.Errorf("%w: %w", ErrCarePersist, err)
}

type recordFile interface {
	io.WriteCloser
	Sync() error
}

func writeRecord(f recordFile, line []byte) error {
	n, err := f.Write(line)
	if err == nil && n != len(line) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func undoWishAppend(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	err = f.Truncate(size)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
