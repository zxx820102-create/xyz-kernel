package kernel

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// CareOffer is an unsigned proposal. No receipt, credit, or owner fields
// travel in a proposal. The author must confirm a specific response.
type CareOffer struct {
	By      string `json:"offer_by"`
	Name    string `json:"offer_name,omitempty"`
	Message string `json:"offer_message,omitempty"`
}

// Keep a bounded, deterministic subset under fan-in. Order is for storage
// only, never a choice of winner. Even the primary must be selected explicitly
// when multiple offers exist.
const maxCareOffers = 8

var ErrCareOfferChoice = errors.New("请刷新回应列表，选择你实际收到的那份帮助")

// Store the canonical tail as an immutable string to preserve CareWish value
// equality and snapshot isolation. The optional JSON field is an ordinary array.
// Empty tails leave single-offer and signed records byte-for-byte unchanged.
type careOfferTail string

func (v careOfferTail) MarshalJSON() ([]byte, error) {
	if v == "" {
		return []byte("[]"), nil
	}
	return []byte(v), nil
}

func (v *careOfferTail) UnmarshalJSON(b []byte) error {
	var tail []CareOffer
	if err := json.Unmarshal(b, &tail); err != nil {
		return err
	}
	if len(tail) >= maxCareOffers {
		return ErrCareOfferChoice
	}
	*v = packCareOffers(tail)
	return nil
}

func packCareOffers(tail []CareOffer) careOfferTail {
	if len(tail) == 0 {
		return ""
	}
	raw, _ := json.Marshal(tail)
	return careOfferTail(raw)
}

func (w CareWish) primaryOffer() CareOffer {
	return CareOffer{By: w.OfferBy, Name: w.OfferName, Message: w.OfferMessage}
}

// Offers returns a detached copy. A confirmed wish retains only the chosen offer.
func (w CareWish) Offers() []CareOffer {
	if w.OfferBy == "" {
		return nil
	}
	var tail []CareOffer
	if w.OtherOffers != "" {
		if err := json.Unmarshal([]byte(w.OtherOffers), &tail); err != nil {
			return nil
		}
	}
	return append([]CareOffer{w.primaryOffer()}, tail...)
}

func compareCareOffers(a, b CareOffer) int {
	if c := strings.Compare(a.By, b.By); c != 0 {
		return c
	}
	if c := strings.Compare(a.Name, b.Name); c != 0 {
		return c
	}
	return strings.Compare(a.Message, b.Message)
}

func (w CareWish) withOffers(offers []CareOffer) CareWish {
	primary := offers[0]
	w.OfferBy, w.OfferName, w.OfferMessage = primary.By, primary.Name, primary.Message
	w.OtherOffers = packCareOffers(offers[1:])
	return w
}

// Accept only sorted, unique tails. Apply the same display checks to every
// response, including ones that aren't currently at the top of the list.
func validCareOffers(w CareWish) bool {
	if w.OtherOffers == "" {
		return true
	}
	if w.Status != "offered" {
		return false
	}
	choices := w.Offers()
	if len(choices) < 2 || len(choices) > maxCareOffers {
		return false
	}
	for i, o := range choices {
		if !validCareOffer(o, w.AuthorID) || (i > 0 && compareCareOffers(choices[i-1], o) >= 0) {
			return false
		}
	}
	return true
}

func validCareOffer(o CareOffer, author string) bool {
	return o.By != "" && o.By != author && len(o.By) <= 1024 && checkChars(o.By, false) == nil &&
		checkName(o.Name) == nil && checkNote(o.Message) == nil
}

// Top-K of a set union is associative, commutative and idempotent with this
// fixed total order. Do not import a peer's version of any other owner field.
func joinCareOffers(local, peer CareWish) CareWish {
	if !validCareOffer(local.primaryOffer(), local.AuthorID) || !validCareOffer(peer.primaryOffer(), local.AuthorID) {
		return local
	}
	offers := append(local.Offers(), peer.Offers()...)
	slices.SortFunc(offers, compareCareOffers)
	offers = slices.Compact(offers)
	return local.withOffers(offers[:min(len(offers), maxCareOffers)])
}

// Recheck the exact proposal under the same lock used for signing. A stale
// browser cannot confirm an absent or edited response, even at the same index.
func (w CareWish) chooseOffer(choice *CareOffer) (CareWish, error) {
	if choice == nil {
		if w.OtherOffers != "" {
			return w, ErrCareOfferChoice
		}
		return w, nil
	}
	if !slices.Contains(w.Offers(), *choice) {
		return w, ErrCareOfferChoice
	}
	return w.withOffers([]CareOffer{*choice}), nil
}
