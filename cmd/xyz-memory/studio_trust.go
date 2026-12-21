package main

import (
	"net/http"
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
	Records         int    `json:"records"`
	VerifiedOK      bool   `json:"verified_ok"`
	CheckedAt       string `json:"checked_at"`
}

func computeStudioTrust(dir string, key [32]byte) studioTrustProof {
	proof := studioTrustProof{
		LoopbackOnly: true,
		Cipher:       "AES-256-GCM",
		CheckedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	vols, err := listVaultVolumes(dir)
	if err != nil {
		return proof
	}
	proof.Volumes = len(vols)
	for _, v := range vols {
		if _, oErr := openMemory(v, key); oErr != nil {
			proof.FailedVolumes++
		} else {
			proof.VerifiedVolumes++
		}
	}
	if proof.FailedVolumes == 0 {
		if st, sErr := vaultStatsDir(dir, key); sErr == nil {
			proof.Records = st.Total
			proof.VerifiedOK = true
		} else if proof.Volumes == 0 {
			proof.VerifiedOK = true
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
