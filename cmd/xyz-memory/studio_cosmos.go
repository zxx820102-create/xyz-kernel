package main

import (
	"net/http"
	"strings"
)

func handleStudioCosmosStatus(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		paths := discoverCausalCapsules(dir)
		if len(paths) == 0 {
			writeStudioJSON(w, map[string]any{"attached": false})
			return
		}
		cartridges := make([]map[string]any, 0, len(paths))
		for _, p := range paths {
			vc, err := loadVerifiedCosmosForVault(dir, p)
			if err != nil {
				writeStudioJSON(w, map[string]any{"attached": false, "error": err.Error()})
				return
			}
			cartridges = append(cartridges, cosmosSummaryMap(vc))
		}
		out := map[string]any{"attached": true, "cartridges": cartridges}
		for k, v := range cartridges[0] {
			out[k] = v
		}
		writeStudioJSON(w, out)
	}
}

func handleStudioCosmosPath(dir, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		target := strings.TrimSpace(r.URL.Query().Get("target"))
		if target == "" {
			http.Error(w, "target is required", http.StatusBadRequest)
			return
		}
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = "B"
		}
		paths := discoverCausalCapsules(dir)
		if len(paths) == 0 {
			http.Error(w, "no cosmos.xyz capsule attached", http.StatusNotFound)
			return
		}
		cartName, p, err := resolveCosmosPathForVault(dir, paths, strings.TrimSpace(r.URL.Query().Get("capsule")), target, mode)
		if err != nil {
			code := http.StatusNotFound
			if strings.Contains(err.Error(), "cosmos capsule") || strings.Contains(err.Error(), "trusted signer") {
				code = http.StatusBadRequest
			}
			http.Error(w, err.Error(), code)
			return
		}
		w.Header().Set("X-XYZ-Cartridge", cartName)
		writeStudioJSON(w, p)
	}
}

// Match the literal HTTP authority without resolving it or accepting all of 127/8.
