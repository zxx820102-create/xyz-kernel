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

// restoreCommand is run on another computer, so it names no path of this one:
// restore then uses the place start will look. Only a vault kept somewhere of
// its own is spelled out, for the person to adapt.
func restoreCommand(vaultDir string) string {
	args := [][2]string{{"--in", "BACKUP_FILE"}, {"--s1", "SHEET_A"}, {"--s2", "SHEET_B"}}
	if !mcpDefaultVault(vaultDir) {
		args = append(args, [2]string{"--key", filepath.Join(filepath.Dir(vaultDir), "owner.key")}, [2]string{"--dir", vaultDir})
	}
	// Everything is quoted: a sheet copied whole ("Share #3: 3-...") has spaces and a #.
	line := "xyz-memory suitcase restore"
	for _, a := range args {
		line += " " + a[0] + " " + shellQuote(a[1]) // PowerShell takes single quotes too
	}
	return line
}
