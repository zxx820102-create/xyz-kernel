package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// A proposal is a sentence an AI hands over for the person to keep. It waits as
// one sealed file in a folder of its own inside the vault folder. Nothing that
// reads the vault looks there: a proposal is not a memory until the person
// presses Save in Studio.
const (
	proposalDir     = ".xyz-proposals"
	maxProposals    = 20 // waiting at the same time
	maxProposalLen  = 600
	maxProposalRefs = 5
)

var (
	proposalFile    = regexp.MustCompile("^[0-9a-f]{32}$")
	errProposalFull = errors.New("too many proposals waiting")
)

type proposal struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	At       string   `json:"at"`
	Replaces []string `json:"replaces"` // full record IDs
}

func proposalPath(vault, id string) string {
	return filepath.Join(vault, proposalDir, id+".xyze")
}

// addProposal stores one proposal and returns how many are waiting. The same
// sentence about the same entries is one proposal, however often it is sent.
func addProposal(vault string, key [32]byte, text string, replaces []string) (int, error) {
	dir := filepath.Join(vault, proposalDir)
	if core.MkdirPrivate(vault) != nil || core.MkdirPrivate(dir) != nil || !restricted(dir) {
		return 0, errPublish
	}
	sum := sha256.Sum256([]byte(text + "\x00" + strings.Join(replaces, " ")))
	p := proposal{ID: hex.EncodeToString(sum[:16]), Text: text, At: time.Now().UTC().Format(timeLayout), Replaces: replaces}
	waiting, err := proposalIDs(vault)
	if err != nil {
		return 0, err
	}
	if slices.Contains(waiting, p.ID) {
		return len(waiting), nil
	}
	if len(waiting) >= maxProposals {
		return len(waiting), errProposalFull
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return 0, err
	}
	return len(waiting) + 1, seal(proposalPath(vault, p.ID), key, raw)
}

func proposalIDs(vault string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(vault, proposalDir))
	if err != nil && !os.IsNotExist(err) {
		return nil, errPrivate
	}
	var ids []string
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".xyze"); ok && proposalFile.MatchString(id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func openProposal(vault string, key [32]byte, id string) (proposal, error) {
	var p proposal
	if !proposalFile.MatchString(id) {
		return p, errUnknown
	}
	raw, err := openMemory(proposalPath(vault, id), key)
	if err != nil {
		return p, errUnknown
	}
	if json.Unmarshal(raw, &p) != nil || p.ID != id {
		return p, errUnknown
	}
	return p, nil
}

// listProposals returns the waiting proposals, oldest first. A file this key
// cannot open is left alone and left out.
func listProposals(vault string, key [32]byte) ([]proposal, error) {
	ids, err := proposalIDs(vault)
	if err != nil {
		return nil, err
	}
	out := []proposal{}
	for _, id := range ids {
		if p, err := openProposal(vault, key, id); err == nil {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b proposal) int { return strings.Compare(a.At, b.At) })
	return out, nil
}

func dropProposal(vault, id string) error {
	if !proposalFile.MatchString(id) {
		return errUnknown
	}
	if err := os.Remove(proposalPath(vault, id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// dropProposalsAbout removes the proposals that retell a forgotten entry.
func dropProposalsAbout(vault string, key [32]byte, recordID string) error {
	waiting, err := listProposals(vault, key)
	for _, p := range waiting {
		if slices.Contains(p.Replaces, recordID) {
			err = errors.Join(err, dropProposal(vault, p.ID))
		}
	}
	return err
}
