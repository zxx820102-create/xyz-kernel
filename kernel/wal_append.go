package kernel

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type walRecordFile interface {
	recordFile
	Stat() (os.FileInfo, error)
}

func openWALAppend(path string) (walRecordFile, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
}

// Owned by one shard. The caller holds the writer lock through publication.
// If rollback fails, refuse further appends rather than splice a fresh record
// onto an uncertain tail. Recovery then requires reopening the shard.
type walAppender struct {
	open    func(string) (walRecordFile, error)
	blocked error
}

func (w *walAppender) append(path string, line []byte, durable bool) error {
	if w.blocked != nil {
		return w.blocked
	}
	open := w.open
	if open == nil {
		open = openWALAppend
	}
	f, err := open(path)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	if durable {
		err = writeRecord(f, line)
		if err == nil && info.Size() == 0 && info.Mode().IsRegular() {
			err = syncDirectory(filepath.Dir(path))
		}
	} else {
		n, e := f.Write(line)
		if n != len(line) && e == nil {
			e = io.ErrShortWrite
		}
		err = errors.Join(e, f.Close())
	}
	if err != nil && info.Mode().IsRegular() {
		if undoErr := undoWishAppend(path, info.Size()); undoErr != nil {
			w.blocked = fmt.Errorf("wal rollback failed, reopen required: %w", undoErr)
			return errors.Join(err, w.blocked)
		}
	}
	return err
}
