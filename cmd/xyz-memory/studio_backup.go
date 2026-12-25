package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// handleStudioBackup hands the page one file with every volume and receipt, the
// same suitcase the command line packs: sealed, checked against its hashes, and
// without the key. The line that opens it on a new computer comes along in a
// header; the capital words are for the person to fill in.
func handleStudioBackup(dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
			return
		}
		tmp, err := os.MkdirTemp("", "xyz-backup-*")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer os.RemoveAll(tmp)
		name := "xyz-memory-backup-" + time.Now().In(searchLoc).Format(time.DateOnly) + ".zip"
		file := filepath.Join(tmp, name)
		if _, err := packSuitcase(dir, key, file); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Header().Set("X-Restore-Command", url.PathEscape(restoreCommand(dir)))
		http.ServeFile(w, r, file)
	}
}

func restoreCommand(vaultDir string) string {
	// Everything is quoted: a sheet copied whole ("Share #3: 3-...") has spaces and a #.
	line := cmdRef() + " suitcase restore"
	for _, a := range [][2]string{{"--in", "BACKUP_FILE"}, {"--s1", "SHEET_A"}, {"--s2", "SHEET_B"},
		{"--key", filepath.Join(filepath.Dir(vaultDir), "owner.key")}, {"--dir", vaultDir}} {
		line += " " + a[0] + " " + shellQuote(a[1]) // PowerShell takes single quotes too
	}
	return line
}
