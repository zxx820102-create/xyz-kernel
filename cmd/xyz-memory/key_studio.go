package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

func handleStudioKeySplit(key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOrigin(w, r) {
			return
		}
		shares, err := splitKey2Of3(key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeStudioJSON(w, map[string]any{
			"scheme": "gf256-shamir-2of3",
			"shares": shares,
		})
	}
}

func handleStudioKeyVerifyRecovery(key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOrigin(w, r) {
			return
		}
		var req struct {
			ShareA string `json:"share_a"`
			ShareB string `json:"share_b"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		got, err := recoverKey2Of3(req.ShareA, req.ShareB)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		matched := subtle.ConstantTimeCompare(got[:], key[:]) == 1
		writeStudioJSON(w, map[string]bool{"matched": matched})
	}
}
