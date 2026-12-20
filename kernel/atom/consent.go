package atom

import (
	"strings"
	"time"
)

// Expired reports whether the retention window has closed at now: forget-now always,
// "until YYYY-MM-DD" from 00:00 UTC of the following day (the named day is still kept).
func (c Consent) Expired(now time.Time) bool {
	if c.Retain == "forget-now" {
		return true
	}
	if d, ok := strings.CutPrefix(c.Retain, "until "); ok {
		t, err := time.Parse("2006-01-02", d)
		return err != nil || !now.UTC().Before(t.AddDate(0, 0, 1))
	}
	return c.Retain != "forever"
}

func (c Consent) namesRecipient(who string) bool {
	k := normParty(who)
	if k == "" {
		return false
	}
	for _, r := range c.Recipients {
		if normParty(r) == k {
			return true
		}
	}
	return false
}

// VisibleTo reports whether viewer may see a at now: retention must be open, then
// public → anyone; named → a party or a listed recipient; self or no consent → a party only.
func (a Atom) VisibleTo(viewer string, now time.Time) bool {
	if a.Consent == nil {
		return isPartyOf(a, viewer)
	}
	if a.Consent.Expired(now) {
		return false
	}
	switch a.Consent.Visibility {
	case "public":
		return true
	case "named":
		return isPartyOf(a, viewer) || a.Consent.namesRecipient(viewer)
	}
	return isPartyOf(a, viewer)
}
