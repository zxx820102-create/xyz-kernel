// Package trispiral implements the Small / Medium / Large XYZ three-tier co-evolution router.
// It is zero-dependency and independently importable by external Go tools and domain guilds.
package trispiral

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
)

// SpiralTier identifies the three nested scales of XYZ co-evolution.
type SpiralTier string

const (
	TierSmallXYZ  SpiralTier = "small-xyz"
	TierMediumXYZ SpiralTier = "medium-xyz"
	TierLargeXYZ  SpiralTier = "large-xyz"
)

// WisdomCapsule is a privacy-stripped, falsifiable evolution unit shared across tiers.
type WisdomCapsule struct {
	ID             string     `json:"id"`
	Tier           SpiralTier `json:"tier"`
	Domain         string     `json:"domain"`
	AuthorID       string     `json:"author_id"`
	Problem        string     `json:"problem"`
	Method         string     `json:"method"`
	Counterexample string     `json:"counterexample"`
	VerifiedBy     string     `json:"verified_by,omitempty"`
	ABGainPct      float64    `json:"ab_gain_pct"`
	ParentIDs      []string   `json:"parent_ids,omitempty"`
}

// FailedLesson preserves a rejected promotion so future humans and agents never repeat it.
type FailedLesson struct {
	CapsuleID string `json:"capsule_id"`
	Domain    string `json:"domain"`
	Reason    string `json:"reason"`
}

// Router orchestrates fail-closed co-evolution across Small, Medium, and Large XYZ.
type Router struct {
	mu            sync.RWMutex
	small         map[string]WisdomCapsule
	medium        map[string]WisdomCapsule
	large         map[string]WisdomCapsule
	failedLessons []FailedLesson
}

// NewRouter creates an empty three-tier evolution router.
func NewRouter() *Router {
	return &Router{
		small:  make(map[string]WisdomCapsule),
		medium: make(map[string]WisdomCapsule),
		large:  make(map[string]WisdomCapsule),
	}
}

func computeWisdomID(c WisdomCapsule) string {
	sum := sha256.Sum256([]byte("xyz-wisdom-v1|" + c.Domain + "|" + c.AuthorID + "|" + c.Problem + "|" + c.Method + "|" + c.Counterexample))
	return hex.EncodeToString(sum[:12])
}

func containsPrivateLeakToken(fields ...string) bool {
	forbidden := []string{
		"/" + "Users" + "/",
		"/" + "Volumes" + "/",
		"@" + "gmail.com",
		"BEGIN " + "PRIVATE KEY",
		"ghp" + "_",
	}
	for _, f := range fields {
		for _, tok := range forbidden {
			if strings.Contains(f, tok) {
				return true
			}
		}
	}
	return false
}

// Validate enforces privacy stripping and falsifiability before any tier entry.
func Validate(c WisdomCapsule) error {
	if strings.TrimSpace(c.Domain) == "" || strings.TrimSpace(c.AuthorID) == "" ||
		strings.TrimSpace(c.Problem) == "" || strings.TrimSpace(c.Method) == "" {
		return fmt.Errorf("ERR_INCOMPLETE_WISDOM_CAPSULE")
	}
	if strings.TrimSpace(c.Counterexample) == "" {
		return fmt.Errorf("ERR_FALSIFIER_REQUIRED")
	}
	if containsPrivateLeakToken(c.Domain, c.AuthorID, c.Problem, c.Method, c.Counterexample) {
		return fmt.Errorf("ERR_PRIVATE_LEAK_IN_WISDOM_CAPSULE")
	}
	return nil
}

// PublishSmall records a personal evolution experiment in Small XYZ.
func (r *Router) PublishSmall(c WisdomCapsule) (WisdomCapsule, error) {
	if err := Validate(c); err != nil {
		return WisdomCapsule{}, err
	}
	c.Tier = TierSmallXYZ
	c.ID = computeWisdomID(c)
	r.mu.Lock()
	r.small[c.ID] = c
	r.mu.Unlock()
	return c, nil
}

// PromoteToMedium promotes a Small XYZ capsule into a Medium XYZ guild spiral iff a
// non-author verifier confirms the counterexample passed.
func (r *Router) PromoteToMedium(id, verifierID string, counterexamplePassed bool) (WisdomCapsule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.small[id]
	if !ok {
		return WisdomCapsule{}, fmt.Errorf("ERR_SMALL_CAPSULE_NOT_FOUND:%s", id)
	}
	if strings.TrimSpace(verifierID) == "" || verifierID == c.AuthorID {
		return WisdomCapsule{}, fmt.Errorf("ERR_NON_AUTHOR_VERIFIER_REQUIRED")
	}
	if !counterexamplePassed {
		r.failedLessons = append(r.failedLessons, FailedLesson{
			CapsuleID: id, Domain: c.Domain, Reason: "COUNTEREXAMPLE_FAILED",
		})
		return WisdomCapsule{}, fmt.Errorf("ERR_COUNTEREXAMPLE_FAILED")
	}
	c.Tier = TierMediumXYZ
	c.VerifiedBy = verifierID
	r.medium[c.ID] = c
	return c, nil
}

// PromoteToLarge promotes a Medium XYZ capsule into Large XYZ iff a non-author verifier
// confirms positive A/B gain and cross-OS CI green. Rejected proposals remain as FailedLessons.
func (r *Router) PromoteToLarge(id, verifierID string, abGainPct float64, crossOSGreen bool) (WisdomCapsule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.medium[id]
	if !ok {
		return WisdomCapsule{}, fmt.Errorf("ERR_MEDIUM_CAPSULE_NOT_FOUND:%s", id)
	}
	if strings.TrimSpace(verifierID) == "" || verifierID == c.AuthorID {
		return WisdomCapsule{}, fmt.Errorf("ERR_NON_AUTHOR_VERIFIER_REQUIRED")
	}
	if abGainPct <= 0 || !crossOSGreen {
		reason := "AB_NO_GAIN"
		if !crossOSGreen {
			reason = "CROSS_OS_CI_RED"
		}
		r.failedLessons = append(r.failedLessons, FailedLesson{
			CapsuleID: id, Domain: c.Domain, Reason: reason,
		})
		return WisdomCapsule{}, fmt.Errorf("ERR_LARGE_PROMOTION_REJECTED:%s", reason)
	}
	c.Tier = TierLargeXYZ
	c.VerifiedBy = verifierID
	c.ABGainPct = abGainPct
	r.large[c.ID] = c
	return c, nil
}

// AbsorbIntoSmall lets any Small XYZ node peacefully inherit verified Large/Medium wisdom.
func (r *Router) AbsorbIntoSmall(id string) (WisdomCapsule, error) {
	r.mu.RLock()
	c, ok := r.large[id]
	if !ok {
		c, ok = r.medium[id]
	}
	r.mu.RUnlock()
	if !ok {
		return WisdomCapsule{}, fmt.Errorf("ERR_UPSTREAM_WISDOM_NOT_FOUND:%s", id)
	}
	r.mu.Lock()
	if _, already := r.small[c.ID]; !already {
		r.small[c.ID] = c
	}
	r.mu.Unlock()
	return c, nil
}

// Counts returns (small, medium, large, failedLessons) counts for live observability.
func (r *Router) Counts() (int, int, int, int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.small), len(r.medium), len(r.large), len(r.failedLessons)
}
