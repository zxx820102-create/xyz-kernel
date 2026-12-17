package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
)

// WishCommons implements the 6th Canonical Core Module (`kernel/commons`):
// The Voluntary 8.3-Billion-Human Wish & Capability Mutual-Aid Commons!
//
// Core human-centered invariants:
//  1. Zero Coercion: every wish and every capability offer is strictly voluntary.
//  2. O(1) Tag Matching: connects a human's real need with willing helpers in microseconds.
//  3. Wish-Maker Sovereignty: ONLY the original wish-maker can confirm a wish fulfilled
//     (a helper can NEVER self-claim credit or fake fulfillment!).
//  4. Privacy Respect: private wishes stay hidden from public broadcast; public wishes join the Wish Sea.
type CommonsWish struct {
	ID          string `json:"id"`
	WisherID    string `json:"wisher_id"`
	Tag         string `json:"tag"` // e.g. "healing/sleep", "edu/math", "code/rust"
	Description string `json:"description"`
	Public      bool   `json:"public"`
	Fulfilled   bool   `json:"fulfilled"`
	HelperID    string `json:"helper_id,omitempty"`
}

type CommonsOffer struct {
	ID       string `json:"id"`
	HelperID string `json:"helper_id"`
	Tag      string `json:"tag"`
	Capacity int    `json:"capacity"`
}

type WishCommons struct {
	mu           sync.RWMutex
	wishes       map[string]*CommonsWish
	offersByTag  map[string][]*CommonsOffer
	fulfilledCnt int64
}

func NewWishCommons() *WishCommons {
	return &WishCommons{
		wishes:      make(map[string]*CommonsWish),
		offersByTag: make(map[string][]*CommonsOffer),
	}
}

// PostWish records a wish. Each optional persist hook runs in order, under the lock, before the
// wish is published; if any hook fails the wish is NOT published.
// Re-posting the same ID never clobbers Fulfilled/Helper; only private->public upgrades Public.
func (c *WishCommons) PostWish(wisherID, tag, desc string, public bool, persist ...func(CommonsWish) error) (CommonsWish, error) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if wisherID == "" || tag == "" || desc == "" {
		return CommonsWish{}, fmt.Errorf("ERR_INVALID_WISH")
	}
	sum := sha256.Sum256([]byte("xyz-wish|" + wisherID + "|" + tag + "|" + desc))
	id := hex.EncodeToString(sum[:10])
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.wishes[id]; ok {
		if !public || old.Public {
			return *old, nil
		}
		cand := *old
		cand.Public = true
		for _, p := range persist {
			if p != nil {
				if err := p(cand); err != nil {
					return CommonsWish{}, err
				}
			}
		}
		old.Public = true
		return *old, nil
	}
	nw := &CommonsWish{ID: id, WisherID: wisherID, Tag: tag, Description: desc, Public: public}
	for _, p := range persist {
		if p != nil {
			if err := p(*nw); err != nil {
				return CommonsWish{}, err
			}
		}
	}
	c.wishes[id] = nw
	return *nw, nil
}

func (c *WishCommons) RegisterOffer(helperID, tag string, capacity int) (CommonsOffer, error) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if helperID == "" || tag == "" || capacity <= 0 {
		return CommonsOffer{}, fmt.Errorf("ERR_INVALID_OFFER")
	}
	sum := sha256.Sum256([]byte("xyz-offer|" + helperID + "|" + tag))
	id := hex.EncodeToString(sum[:10])
	o := &CommonsOffer{ID: id, HelperID: helperID, Tag: tag, Capacity: capacity}
	c.mu.Lock()
	c.offersByTag[tag] = append(c.offersByTag[tag], o)
	c.mu.Unlock()
	return *o, nil
}

// MatchHelpers finds voluntary helpers for a wish in O(1) tag lookup without exposing private wishes publicly.
func (c *WishCommons) MatchHelpers(wishID string) ([]CommonsOffer, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	w, ok := c.wishes[wishID]
	if !ok {
		return nil, fmt.Errorf("ERR_WISH_NOT_FOUND")
	}
	offers := c.offersByTag[w.Tag]
	out := make([]CommonsOffer, 0, len(offers))
	for _, o := range offers {
		if o.HelperID != w.WisherID && o.Capacity > 0 {
			out = append(out, *o)
		}
	}
	return out, nil
}

// ConfirmFulfilled records verified fulfillment — ONLY callable by the original wish-maker!
// Each optional persist hook runs in order before the in-memory state changes; if one fails nothing changes.
// DistributedWishSea.ConfirmFulfilledDurable passes the public-sync hook; with no hook it is memory-only.
func (c *WishCommons) ConfirmFulfilled(wishID, callerID, helperID string, persist ...func(CommonsWish) error) (CommonsWish, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	w, ok := c.wishes[wishID]
	if !ok {
		return CommonsWish{}, fmt.Errorf("ERR_WISH_NOT_FOUND")
	}
	if callerID != w.WisherID {
		return CommonsWish{}, fmt.Errorf("ERR_ONLY_WISHER_CAN_CONFIRM_FULFILLMENT")
	}
	if helperID == "" || helperID == w.WisherID {
		return CommonsWish{}, fmt.Errorf("ERR_INVALID_HELPER")
	}
	next := *w
	if !next.Fulfilled {
		next.Fulfilled = true
		next.HelperID = helperID
	}
	for _, p := range persist {
		if p == nil {
			continue
		}
		if err := p(next); err != nil {
			return CommonsWish{}, err
		}
	}
	if !w.Fulfilled {
		c.fulfilledCnt++
	}
	*w = next
	return next, nil
}
