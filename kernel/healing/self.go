package healing

import (
	"strings"
	"time"
	"unicode/utf8"
)

// SelfNote is deliberately outside Spiral: no Heart, Event, loop or receipt.
// Its caller checks ownership and that the wish is unanswered before sealing it.
type SelfNote struct {
	Text    string
	ReadyAt time.Time
}

const SelfDelay = 24 * time.Hour

func LeaveForSelf(text string, now time.Time) (SelfNote, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return SelfNote{}, ErrEmpty
	}
	if utf8.RuneCountInString(text) > MaxWishRunes {
		return SelfNote{}, ErrTooLong
	}
	if err := EthicsCheck(text); err != nil {
		return SelfNote{}, err
	}
	return SelfNote{Text: text, ReadyAt: now.Add(SelfDelay)}, nil
}

// ReturnToSelf withholds the words until the clock reaches ReadyAt.
func (note SelfNote) ReturnToSelf(now time.Time) (string, error) {
	if note.ReadyAt.IsZero() || now.Before(note.ReadyAt) {
		return "", nil
	}
	return say(note.Text)
}
