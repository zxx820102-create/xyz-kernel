package atom

import (
	"strings"
	"time"
)

// PendingCorrection lists a remote superseding atom that targets an atom already in local, is
// consented for this viewer and has not expired. MergeAtomsFor never applies it and the local
// atoms stay unchanged. Only ids are listed, not content. Author is what the remote record claims;
// it is not verified here.
type PendingCorrection struct {
	RemoteID   string `json:"remote_id"`
	Supersedes string `json:"supersedes"`
	Author     string `json:"author,omitempty"`
}

// MergeReport summarizes a decentralized P2P merge between two offline Atom logs.
type MergeReport struct {
	Added               int                 `json:"added"`
	SkippedDuplicate    int                 `json:"skipped_duplicate"`
	SkippedPrivate      int                 `json:"skipped_private"`
	SkippedInvalid      int                 `json:"skipped_invalid"`
	SkippedUnauthorized int                 `json:"skipped_unauthorized"`
	SkippedExpired      int                 `json:"skipped_expired"`
	PendingCorrections  []PendingCorrection `json:"pending_corrections,omitempty"`
	// RemoteUnread counts remote lines that could not be read at all (corrupt, cut off, over the line
	// limit). MergeAtomsFor never sees them; the caller that read the remote file fills this in.
	RemoteUnread ReadStats `json:"remote_unread"`
}

// MergeOptions names the receiving party (for named visibility) and the clock used for retention.
type MergeOptions struct {
	Self string
	Now  time.Time
}

// MergeAtomsFor merges remote atoms into local without a central server. A remote atom is taken only if
// it is valid, carries explicit consent to pass (pass=allow), is public or names opts.Self as a recipient,
// its retention is still open, it does not try to supersede anything (a peer cannot prove it is a party),
// and its ID (exactly, no surrounding spaces) is new. Each remote atom is re-encoded exactly as the log would
// write it, so one that would exceed the line limit is counted in SkippedInvalid instead of failing the batch.
func MergeAtomsFor(local, remote []Atom, opts MergeOptions) ([]Atom, MergeReport) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	seen := make(map[string]bool, len(local)+len(remote))
	out := make([]Atom, 0, len(local)+len(remote))
	for _, a := range local {
		seen[strings.TrimSpace(a.ID)] = true
		out = append(out, a)
	}
	var rep MergeReport
	for _, r := range remote {
		id := strings.TrimSpace(r.ID)
		switch {
		case !encodable(r):
			rep.SkippedInvalid++
		case seen[id]:
			rep.SkippedDuplicate++
		case r.Consent == nil || r.Supersedes != "":
			rep.SkippedUnauthorized++
			if pc, ok := pendingCorrectionFor(r, seen, opts.Self, now); ok {
				rep.PendingCorrections = append(rep.PendingCorrections, pc)
			}
		case r.Consent.Visibility == "self" || r.Consent.Pass != "allow":
			rep.SkippedPrivate++
		case r.Consent.Expired(now):
			rep.SkippedExpired++
		case r.Consent.Visibility == "named" && !r.Consent.namesRecipient(opts.Self):
			rep.SkippedUnauthorized++
		default:
			seen[id] = true
			out = append(out, r)
			rep.Added++
		}
	}
	return out, rep
}

func encodable(a Atom) bool {
	_, err := encodeRecord(a)
	return err == nil
}

func pendingCorrectionFor(r Atom, localIDs map[string]bool, self string, now time.Time) (PendingCorrection, bool) {
	target := strings.TrimSpace(r.Supersedes)
	if target == "" || !localIDs[target] || r.Consent == nil {
		return PendingCorrection{}, false
	}
	if r.Consent.Visibility == "self" || r.Consent.Pass != "allow" || r.Consent.Expired(now) {
		return PendingCorrection{}, false
	}
	if r.Consent.Visibility == "named" && !r.Consent.namesRecipient(self) {
		return PendingCorrection{}, false
	}
	return PendingCorrection{
		RemoteID:   strings.TrimSpace(r.ID),
		Supersedes: target,
		Author:     strings.TrimSpace(r.Author),
	}, true
}
