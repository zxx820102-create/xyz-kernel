package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
)

// BountySubmission represents one helper's real contribution toward a shared Care Bounty.
type BountySubmission struct {
	HelperID    string `json:"helper_id"`
	Summary     string `json:"summary"`
	SubmittedAt int64  `json:"submitted_at"`
}

// CareBounty improves on legacy winner-takes-all bounty platforms in three ways:
//  1. Real Escrow Lock: sponsor's Care Credits are escrowed upfront (no rug-pulling helpers).
//  2. Multi-Winner Collaborative Split: sponsor can share the bounty across MULTIPLE helpers
//     (e.g., 60% solver + 25% reviewer + 15% translator), turning rivalry into mutual aid!
//  3. Time-Safe Deadlines: unfulfilled expired bounties refund cleanly; ghosted bounties with
//     real submissions can be fairly settled after the grace window instead of freezing forever.
type CareBounty struct {
	ID           string                      `json:"id"`
	SponsorID    string                      `json:"sponsor_id"`
	Title        string                      `json:"title"`
	EscrowAmount float64                     `json:"escrow_amount"`
	DeadlineUnix int64                       `json:"deadline_unix"`
	GraceSec     int64                       `json:"grace_sec"`
	Status       string                      `json:"status"` // "open", "settled", "refunded"
	Submissions  map[string]BountySubmission `json:"submissions"`
	Payouts      map[string]float64          `json:"payouts,omitempty"`
}

// CareBountyBook manages Care Credit balances, multi-helper escrowed bounties, and time-safe settlement.
type CareBountyBook struct {
	Balances map[string]float64
	Bounties map[string]*CareBounty
}

func NewCareBountyBook() *CareBountyBook {
	return &CareBountyBook{
		Balances: make(map[string]float64),
		Bounties: make(map[string]*CareBounty),
	}
}

// Credit retains the original no-result API. Invalid credits have no effect.
// New callers should use CreditChecked to receive the reason.
func (b *CareBountyBook) Credit(actorID string, amount float64) {
	_ = b.CreditChecked(actorID, amount)
}

func (b *CareBountyBook) CreditChecked(actorID string, amount float64) error {
	if actorID == "" || b.Balances == nil || amount <= 0 {
		return fmt.Errorf("ERR_BOUNTY_INVALID_ARGS")
	}
	units, err := bountyUnits(amount)
	if err != nil {
		return err
	}
	next, err := addBountyUnits(b.Balances[actorID], units)
	if err != nil {
		return err
	}
	b.Balances[actorID] = next
	return nil
}

// PostBounty locks `amount` from sponsor's Care Credits into escrow until settled or refunded.
func (b *CareBountyBook) PostBounty(sponsorID, title string, amount float64, nowUnix, deadlineUnix, graceSec int64) (*CareBounty, error) {
	if sponsorID == "" || title == "" || amount <= 0 || deadlineUnix <= nowUnix || !validBountyExpiry(deadlineUnix, graceSec) || b.Balances == nil || b.Bounties == nil {
		return nil, fmt.Errorf("ERR_BOUNTY_INVALID_ARGS")
	}
	lock, err := bountyUnits(amount)
	if err != nil {
		return nil, err
	}
	have, err := balanceUnits(b.Balances[sponsorID])
	if err != nil {
		return nil, err
	}
	if have < lock {
		return nil, fmt.Errorf("ERR_BOUNTY_INSUFFICIENT_CREDITS: have=%.4f need=%.4f", b.Balances[sponsorID], amount)
	}

	sum := sha256.Sum256([]byte(fmt.Sprintf("xyz-bounty-v1|%s|%s|%.4f|%d", sponsorID, title, amount, nowUnix)))
	id := hex.EncodeToString(sum[:8])
	if _, exists := b.Bounties[id]; exists {
		return nil, fmt.Errorf("ERR_BOUNTY_DUPLICATE")
	}
	b.Balances[sponsorID] = bountyAmount(have - lock)
	bt := &CareBounty{
		ID:           id,
		SponsorID:    sponsorID,
		Title:        title,
		EscrowAmount: amount,
		DeadlineUnix: deadlineUnix,
		GraceSec:     graceSec,
		Status:       "open",
		Submissions:  make(map[string]BountySubmission),
	}
	b.Bounties[id] = bt
	return bt, nil
}

// SubmitWork lets any number of independent helpers participate in the same bounty before deadline.
func (b *CareBountyBook) SubmitWork(bountyID, helperID, summary string, nowUnix int64) error {
	bt, ok := b.Bounties[bountyID]
	if !ok || bt == nil {
		return fmt.Errorf("ERR_BOUNTY_NOT_FOUND:%s", bountyID)
	}
	if bt.Status != "open" {
		return fmt.Errorf("ERR_BOUNTY_NOT_OPEN:%s", bt.Status)
	}
	if nowUnix > bt.DeadlineUnix {
		return fmt.Errorf("ERR_BOUNTY_DEADLINE_PASSED")
	}
	if helperID == "" || helperID == bt.SponsorID || summary == "" {
		return fmt.Errorf("ERR_BOUNTY_INVALID_HELPER_OR_SELF")
	}
	if bt.Submissions == nil {
		bt.Submissions = make(map[string]BountySubmission)
	}
	bt.Submissions[helperID] = BountySubmission{HelperID: helperID, Summary: summary, SubmittedAt: nowUnix}
	return nil
}

// AwardSplit settles an open bounty by distributing 100% of the escrowed Care Credits across
// one or more verified submitters according to sponsor-chosen weights (eliminating winner-takes-all!).
func (b *CareBountyBook) AwardSplit(bountyID, callerID string, shares map[string]float64) (map[string]float64, error) {
	bt, ok := b.Bounties[bountyID]
	if !ok || bt == nil {
		return nil, fmt.Errorf("ERR_BOUNTY_NOT_FOUND:%s", bountyID)
	}
	if bt.Status != "open" {
		return nil, fmt.Errorf("ERR_BOUNTY_ALREADY_CLOSED")
	}
	if callerID != bt.SponsorID {
		return nil, fmt.Errorf("ERR_ONLY_SPONSOR_MAY_AWARD")
	}
	return b.settleBounty(bt, shares)
}

// Preflight every balance before changing the ledger. Like PostBounty, the
// caller must serialize mutations (the HTTP handler owns the route lock).
func (b *CareBountyBook) settleBounty(bt *CareBounty, shares map[string]float64) (map[string]float64, error) {
	pot, err := bountyUnits(bt.EscrowAmount)
	if err != nil || pot <= 0 || b.Balances == nil {
		return nil, fmt.Errorf("ERR_BOUNTY_INVALID_ESCROW")
	}
	parts, total, err := bountyWeights(bt, shares)
	if err != nil {
		return nil, err
	}
	allocateBounty(pot, parts, total)
	payouts := make(map[string]float64, len(parts))
	balances := make(map[string]float64, len(parts))
	for _, p := range parts {
		balance, err := addBountyUnits(b.Balances[p.id], p.units)
		if err != nil {
			return nil, err
		}
		balances[p.id] = balance
		payouts[p.id] = bountyAmount(p.units)
	}
	maps.Copy(b.Balances, balances)
	bt.Payouts = payouts
	bt.Status = "settled"
	return maps.Clone(payouts), nil
}

// ResolveExpired enforces time-safety after DeadlineUnix + GraceSec:
//   - Zero submissions -> 100% clean refund to Sponsor.
//   - Unresolved submissions after grace period -> fair equal split across all submitters (anti-ghosting!).
func (b *CareBountyBook) ResolveExpired(bountyID string, nowUnix int64) (string, error) {
	bt, ok := b.Bounties[bountyID]
	if !ok || bt == nil {
		return "", fmt.Errorf("ERR_BOUNTY_NOT_FOUND:%s", bountyID)
	}
	if bt.Status != "open" {
		return bt.Status, nil
	}
	if !validBountyExpiry(bt.DeadlineUnix, bt.GraceSec) {
		return "", fmt.Errorf("ERR_BOUNTY_INVALID_EXPIRY")
	}
	if nowUnix <= bt.DeadlineUnix+bt.GraceSec {
		return "", fmt.Errorf("ERR_BOUNTY_NOT_YET_EXPIRED")
	}
	if len(bt.Submissions) == 0 {
		if err := b.CreditChecked(bt.SponsorID, bt.EscrowAmount); err != nil {
			return "", err
		}
		bt.Status = "refunded"
		return "refunded", nil
	}
	shares := make(map[string]float64, len(bt.Submissions))
	for id := range bt.Submissions {
		shares[id] = 1
	}
	if _, err := b.settleBounty(bt, shares); err != nil {
		return "", err
	}
	return "settled_anti_ghost", nil
}
