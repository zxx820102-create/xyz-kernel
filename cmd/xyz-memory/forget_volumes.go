package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// forgetVolumes is written by forgets made since this file exists: the keyed
// tag of each forgotten ID, and the sha256 of every volume file forget
// rewrote. Each seal uses a fresh nonce, so a note saved again later is a new
// file that never matches; only a byte copy of a pre-forget volume does.
type forgetVolumes struct {
	IDs     []string `json:"id_hmac_sha256"`
	Volumes []string `json:"volume_sha256"`
	// Unlisted: IDs saved again by hand after an older build forgot them. Their
	// earlier copies are in no list, so a later forget still hides them everywhere.
	Unlisted []string `json:"unlisted_id_hmac_sha256,omitempty"`
}

func readForgetVolumes(dir string, key [32]byte) (forgetVolumes, error) {
	var fv forgetVolumes
	path := filepath.Join(dir, forgetVolumesFile)
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return fv, nil
	}
	raw, err := openMemory(path, key)
	if err != nil || !canonicalReceipt(raw, &fv) {
		return fv, errPrivate
	}
	for _, s := range slices.Concat(fv.IDs, fv.Volumes, fv.Unlisted) {
		if !digest.MatchString(s) {
			return fv, errPrivate
		}
	}
	return fv, nil
}

// recordForgetVolumes runs under the forget lock before the plan is sealed.
// The file stays out of the stage, so an older build that recovers an
// interrupted stage never meets an unknown name. If this forget then fails,
// the list only names volumes that still hold the ID; without a receipt for
// it nothing is hidden, and with one they are stale copies anyway.
func recordForgetVolumes(dir string, key [32]byte, id string, paths []string, tagID bool) error {
	fv, err := readForgetVolumes(dir, key)
	if err != nil {
		return err
	}
	if tagID {
		fv.IDs = append(fv.IDs, receiptTag(key, "id", id))
	}
	for _, p := range paths {
		if !forgetVolumeName(filepath.Base(p)) {
			continue
		}
		sum, err := forgetFileHash(p)
		if err != nil {
			return err
		}
		if sum != "" {
			fv.Volumes = append(fv.Volumes, sum)
		}
	}
	return writeForgetVolumes(dir, key, fv)
}

func writeForgetVolumes(dir string, key [32]byte, fv forgetVolumes) error {
	slices.Sort(fv.IDs)
	slices.Sort(fv.Volumes)
	slices.Sort(fv.Unlisted)
	fv.IDs, fv.Volumes, fv.Unlisted = slices.Compact(fv.IDs), slices.Compact(fv.Volumes), slices.Compact(fv.Unlisted)
	raw, err := json.Marshal(fv)
	if err != nil || len(raw) > maxJSON {
		return errPublish
	}
	tmp, err := os.MkdirTemp(dir, ".xyz-memory-*")
	if err != nil {
		return errPublish
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, forgetVolumesFile)
	if err := seal(staged, key, raw); err != nil {
		return err
	}
	if os.Rename(staged, filepath.Join(dir, forgetVolumesFile)) != nil {
		return errPublish
	}
	return syncVaultDir(dir)
}
