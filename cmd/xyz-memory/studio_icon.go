package main

import (
	"encoding/json"
	"net/http"
	"runtime"
)

// iconReturnText (候选措辞) is the closing line once the icon is on the desktop.
func iconReturnText() (zh, en string) {
	return "已安全关闭，已经在写的东西都写完了。\n下次回来：双击桌面上的「" + launcherBaseName + "」图标。\n这一页可以关掉了。",
		"Stopped safely; anything already being written was finished first.\nTo come back: double-click the \"" + launcherBaseName + "\" icon on your desktop.\nYou can close this page now."
}

// handleStudioIcon: GET tells the page whether the icon is on the desktop; POST adds or
// removes it, behind the same token and same-origin gate as every other write.
func handleStudioIcon(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var state string
		if r.Method == http.MethodPost {
			if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOriginJSON(w, r) {
				return
			}
			var req struct {
				Action string `json:"action"`
			}
			err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req)
			if err != nil || (req.Action != "add" && req.Action != "remove") {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if state, err = changeIcon(dir, req.Action); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		} else {
			if !requireStudioAuth(w, r, http.MethodGet, token) {
				return
			}
			state, _ = changeIcon(dir, "") // looks only, and waits for a press that is being carried out
		}
		writeStudioJSON(w, map[string]string{"state": state, "name": launcherBaseName, "os": runtime.GOOS})
	}
}
