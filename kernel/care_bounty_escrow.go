package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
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

func (b *CareBountyBook) Credit(actorID string, amount float64) {
	if actorID != "" && amount > 0 {
		b.Balances[actorID] += amount
	}
}

// PostBounty locks `amount` from sponsor's Care Credits into escrow until settled or refunded.
func (b *CareBountyBook) PostBounty(sponsorID, title string, amount float64, nowUnix, deadlineUnix, graceSec int64) (*CareBounty, error) {
	if sponsorID == "" || title == "" || amount <= 0 || deadlineUnix <= nowUnix {
		return nil, fmt.Errorf("ERR_BOUNTY_INVALID_ARGS")
	}
	if b.Balances[sponsorID] < amount {
		return nil, fmt.Errorf("ERR_BOUNTY_INSUFFICIENT_CREDITS: have=%.2f need=%.2f", b.Balances[sponsorID], amount)
	}
	b.Balances[sponsorID] -= amount
	sum := sha256.Sum256([]byte(fmt.Sprintf("xyz-bounty-v1|%s|%s|%.4f|%d", sponsorID, title, amount, nowUnix)))
	id := hex.EncodeToString(sum[:8])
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
	if !ok {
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
	bt.Submissions[helperID] = BountySubmission{HelperID: helperID, Summary: summary, SubmittedAt: nowUnix}
	return nil
}

// AwardSplit settles an open bounty by distributing 100% of the escrowed Care Credits across
// one or more verified submitters according to sponsor-chosen weights (eliminating winner-takes-all!).
func (b *CareBountyBook) AwardSplit(bountyID, callerID string, shares map[string]float64) (map[string]float64, error) {
	bt, ok := b.Bounties[bountyID]
	if !ok {
		return nil, fmt.Errorf("ERR_BOUNTY_NOT_FOUND:%s", bountyID)
	}
	if bt.Status != "open" {
		return nil, fmt.Errorf("ERR_BOUNTY_ALREADY_CLOSED")
	}
	if callerID != bt.SponsorID {
		return nil, fmt.Errorf("ERR_ONLY_SPONSOR_MAY_AWARD")
	}
	if len(shares) == 0 {
		return nil, fmt.Errorf("ERR_EMPTY_SHARES")
	}
	totalW := 0.0
	for helperID, w := range shares {
		if w <= 0 {
			return nil, fmt.Errorf("ERR_NON_POSITIVE_SHARE:%s", helperID)
		}
		if _, submitted := bt.Submissions[helperID]; !submitted {
			return nil, fmt.Errorf("ERR_HELPER_DID_NOT_SUBMIT:%s", helperID)
		}
		totalW += w
	}
	payouts := make(map[string]float64, len(shares))
	for helperID, w := range shares {
		amt := math.Round((bt.EscrowAmount*(w/totalW))*10000) / 10000
		payouts[helperID] = amt
		b.Balances[helperID] += amt
	}
	bt.Payouts = payouts
	bt.Status = "settled"
	return payouts, nil
}

// ResolveExpired enforces time-safety after DeadlineUnix + GraceSec:
//   - Zero submissions -> 100% clean refund to Sponsor.
//   - Unresolved submissions after grace period -> fair equal split across all submitters (anti-ghosting!).
func (b *CareBountyBook) ResolveExpired(bountyID string, nowUnix int64) (string, error) {
	bt, ok := b.Bounties[bountyID]
	if !ok {
		return "", fmt.Errorf("ERR_BOUNTY_NOT_FOUND:%s", bountyID)
	}
	if bt.Status != "open" {
		return bt.Status, nil
	}
	if nowUnix <= bt.DeadlineUnix+bt.GraceSec {
		return "", fmt.Errorf("ERR_BOUNTY_NOT_YET_EXPIRED")
	}
	if len(bt.Submissions) == 0 {
		b.Balances[bt.SponsorID] += bt.EscrowAmount
		bt.Status = "refunded"
		return "refunded", nil
	}
	// Anti-ghosting fair split among all helpers who submitted before the deadline!
	share := bt.EscrowAmount / float64(len(bt.Submissions))
	bt.Payouts = make(map[string]float64, len(bt.Submissions))
	for helperID := range bt.Submissions {
		bt.Payouts[helperID] = share
		b.Balances[helperID] += share
	}
	bt.Status = "settled"
	return "settled_anti_ghost", nil
}
