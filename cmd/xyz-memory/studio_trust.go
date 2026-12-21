package main

import (
	"net/http"
	"path/filepath"
	"sync"
	"time"
)

// studioTrustProof is a live, locally computed verification snapshot for the
// Studio UI so a person never has to rely on marketing claims — every number is
// checked against disk with the active key on demand.
type studioTrustProof struct {
	LoopbackOnly    bool   `json:"loopback_only"`
	Cipher          string `json:"cipher"`
	Volumes         int    `json:"volumes"`
	VerifiedVolumes int    `json:"verified_volumes"`
	FailedVolumes   int    `json:"failed_volumes"`
	// Records is null when any volume cannot be read: "could not count" must not read as "0 memories".
	Records     *int     `json:"records"`
	FailedFiles []string `json:"failed_files"`
	ListError   bool     `json:"list_error"`
	// StatsError: every volume opens, but the volumes together cannot be counted (e.g. the same record
	// differs between two volumes). It is a different failure from "a volume will not open".
	StatsError bool   `json:"stats_error"`
	VerifiedOK bool   `json:"verified_ok"`
	CheckedAt  string `json:"checked_at"`
}

func computeStudioTrust(dir string, key [32]byte) studioTrustProof {
	proof := studioTrustProof{
		LoopbackOnly: true,
		Cipher:       "AES-256-GCM",
		CheckedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	proof.FailedFiles = []string{}
	vols, err := listVaultVolumes(dir)
	if err != nil {
		proof.ListError = true
		return proof
	}
	proof.Volumes = len(vols)
	for _, v := range vols {
		if _, oErr := openMemory(v, key); oErr != nil {
			proof.FailedVolumes++
			proof.FailedFiles = append(proof.FailedFiles, filepath.Base(v)) // file name only, never the directory
		} else {
			proof.VerifiedVolumes++
		}
	}
	if proof.FailedVolumes == 0 {
		if st, sErr := vaultStatsDir(dir, key); sErr == nil {
			n := st.Total
			proof.Records = &n
			proof.VerifiedOK = true
		} else if proof.Volumes == 0 {
			zero := 0
			proof.Records = &zero
			proof.VerifiedOK = true
		} else {
			proof.StatsError = true
		}
	}
	return proof
}

func handleStudioTrust(mu *sync.Mutex, dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodGet, token) {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		writeStudioJSON(w, computeStudioTrust(dir, key))
	}
}
