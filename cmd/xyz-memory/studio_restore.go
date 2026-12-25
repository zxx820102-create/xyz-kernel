package main

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const maxRestoreFile = 1 << 30

// Candidate wording (候选措辞).
var (
	errNotABackup    = errors.New("这不是记忆室存出来的备份文件，或者没有下载完整。什么都没动。 / This is not a backup file made by the memory room, or it is incomplete. Nothing was changed.")
	errBackupLocked  = errors.New("这两份恢复份额拼出的钥匙打不开这个备份。请确认两份是同一次抄的、就是给这个备份那把钥匙抄的，再逐字核对。什么都没动。 / The key from these two shares does not open this backup. Check that both come from the same set, made for this backup's key, and check them character by character. Nothing was changed.")
	errRestoreTooBig = errors.New("这个备份超过 1 GB，网页上收不了。请在终端用 suitcase restore 还原。什么都没动。 / This backup is over 1 GB, too big for the page. Use suitcase restore in a terminal. Nothing was changed.")
)

// restoreInto adds what a backup holds to the vault in use, sealed with the key
// in use: it brings memories back on a new computer and joins two computers
// that each have a key of their own. Nothing here is replaced or removed.
// What was forgotten in the backup's vault stays out, and so does what was
// forgotten here.
func restoreInto(dir string, key [32]byte, file, shareA, shareB string) (res restored, err error) {
	old, err := recoverKey2Of3(shareA, shareB)
	if err != nil {
		return res, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(file), "vault-*")
	if err != nil {
		return res, err
	}
	from := filepath.Join(tmp, "vault")
	if _, err := restoreSuitcase(file, old, from); err != nil {
		if strings.Contains(err.Error(), "failed decryption") {
			return res, errBackupLocked
		}
		return res, errors.Join(errNotABackup, err)
	}
	snap, err := defaultVaultCache.snapshot(from, old)
	defaultVaultCache.invalidate(from, old)
	if err != nil {
		return res, err
	}
	res.sameKey = old == key
	if res.ingestResult, err = ingest(dir, key, snap.records(), ingestHow{from: snap, was: map[string]record{}}); err != nil {
		return res, err
	}
	forgot, err := takeReceipts(dir, key, from, old)
	res.staysOut, res.mayReturn = forgot && err == nil, err != nil
	return res, nil // the memories are in; what could not be taken along is said
}

type restored struct {
	ingestResult
	sameKey bool
	// What was forgotten on the other computer: staysOut also when an old export
	// is imported here later; mayReturn when its receipt could not be taken over.
	staysOut, mayReturn bool
}

// handleStudioRestore takes the backup file as the body. A page of another
// origin cannot send application/zip without asking first.
func handleStudioRestore(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOrigin(w, r) {
			return
		}
		if r.Header.Get("Content-Type") != "application/zip" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		tmp, err := os.MkdirTemp("", "xyz-restore-*")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer os.RemoveAll(tmp)
		file := filepath.Join(tmp, "backup.zip")
		if err := saveBody(file, http.MaxBytesReader(w, r.Body, maxRestoreFile)); err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		mu.Lock()
		res, err := restoreInto(dir, key, file, shareHeader(r, "X-Share-A"), shareHeader(r, "X-Share-B"))
		mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeStudioJSON(w, map[string]any{"added": res.Added, "skipped": res.Skipped - res.Blocked, "forgotten_here": res.Blocked, "same_key": res.sameKey,
			"forgotten_there": res.staysOut, "may_return": res.mayReturn, "unsure_forgotten": res.Unsure})
	}
}

// shareHeader: the page encodes what the person typed, which may hold any character.
func shareHeader(r *http.Request, name string) string {
	s, err := url.PathUnescape(r.Header.Get(name))
	if err != nil {
		return ""
	}
	return s
}

func saveBody(file string, body io.Reader) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	core.SecurePrivateFile(file) // before anything is in it: 0600 alone means nothing on Windows
	_, err = io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return errRestoreTooBig
	}
	return err
}
