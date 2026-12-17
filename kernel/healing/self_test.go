package healing

import (
	"strings"
	"testing"
	"time"
)

func TestSelfNoteIsNotAHeart(t *testing.T) {
	s := fresh(t, 甲, 乙)
	id, err := s.Write(甲, "one")
	want(t, err, nil)
	want(t, s.Remember(id), nil)
	before := len(s.Events())
	now := s.Now()
	for _, tc := range []struct {
		text string
		err  error
	}{
		{" ", ErrEmpty}, {strings.Repeat("x", MaxWishRunes+1), ErrTooLong}, {"Love cures.", ErrForbidden},
	} {
		_, err := LeaveForSelf(tc.text, now)
		want(t, err, tc.err)
	}
	note, err := LeaveForSelf("  later  ", now)
	want(t, err, nil)
	if text, err := note.ReturnToSelf(now); err != nil || text != "" {
		t.Fatal("too early")
	}
	if text, err := note.ReturnToSelf(now.Add(24 * time.Hour)); err != nil || text != "later" {
		t.Fatal("not returned")
	}
	note.Text = "Love cures."
	_, err = note.ReturnToSelf(now.Add(24 * time.Hour))
	want(t, err, ErrForbidden)
	recall, err := s.Return(甲)
	want(t, err, nil)
	if recall.Completed || s.Hearts(id) != 0 || len(s.Events()) != before || s.StrangerLoops() != 0 || StrangerSelfLoops(s.Events()) != 0 {
		t.Fatal("self note counted")
	}
}

func TestReceivedHeartByGiver(t *testing.T) {
	s := fresh(t, 甲, 乙, 丙)
	id, heart := received(t, s)
	_, err := s.ReceivedHeart("missing", 乙.ID)
	want(t, err, ErrNoWish)
	_, err = s.ReceivedHeart(id, 丙.ID)
	want(t, err, ErrNoHeart)
	got, err := s.ReceivedHeart(id, 乙.ID)
	want(t, err, nil)
	if got != heart {
		t.Fatal("wrong source")
	}
}
