package kernel

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
)

// A credit consists of 10,000 indivisible units. Float fields remain the Go/JSON
// interface only. Use a conservative bound so every unit round-trips through
// float64 credits and JSON (the error after scaling back is < 0.5 unit).
const bountyScale = 10000
const maxBountyUnits int64 = 1 << 51

func bountyAmount(units int64) float64 { return float64(units) / bountyScale }

func bountyUnits(amount float64) (int64, error) {
	if !(amount >= 0 && amount <= bountyAmount(maxBountyUnits)) {
		return 0, fmt.Errorf("ERR_BOUNTY_OUT_OF_RANGE")
	}
	n := int64(math.Round(amount * bountyScale))
	if bountyAmount(n) != amount {
		return 0, fmt.Errorf("ERR_BOUNTY_PRECISION: use multiples of 0.0001")
	}
	return n, nil
}

// Older ledgers accumulated floats, e.g. 0.1+0.2. Only for existing balances,
// tolerate up to 8 ULPs and at most 1e-10 credits of legacy arithmetic noise.
// A fractional unit from an old automatic payout requires explicit reconciliation.
func balanceUnits(amount float64) (int64, error) {
	units, err := bountyUnits(amount)
	if err == nil || !(amount > 0 && amount <= bountyAmount(maxBountyUnits)) {
		return units, err
	}
	rounded := int64(math.Round(amount * bountyScale))
	ulp := math.Nextafter(amount, math.Inf(1)) - amount
	if math.Abs(amount-bountyAmount(rounded)) <= math.Min(8*ulp, 1e-10) {
		return rounded, nil
	}
	return 0, err
}

func addBountyUnits(balance float64, delta int64) (float64, error) {
	old, err := balanceUnits(balance)
	if err != nil {
		return 0, err
	}
	if delta < 0 || delta > maxBountyUnits-old {
		return 0, fmt.Errorf("ERR_BOUNTY_BALANCE_OVERFLOW")
	}
	return bountyAmount(old + delta), nil
}

// CheckBountyBook validates a restored ledger without rewriting historical
// payouts. A precision mismatch is not file corruption. Never quarantine it.
func (b *CareBountyBook) CheckBountyBook() error {
	if b.Balances == nil || b.Bounties == nil {
		return fmt.Errorf("ERR_BOUNTY_UNINITIALIZED")
	}
	for _, amount := range b.Balances {
		if _, err := balanceUnits(amount); err != nil {
			return fmt.Errorf("balance requires reconciliation: %w", err)
		}
	}
	for id, bt := range b.Bounties {
		if bt == nil || bt.ID != id || bt.SponsorID == "" {
			return fmt.Errorf("ERR_BOUNTY_INVALID_RECORD")
		}
		switch bt.Status {
		case "open":
			if _, err := bountyUnits(bt.EscrowAmount); err != nil || bt.EscrowAmount <= 0 {
				return fmt.Errorf("open bounty requires reconciliation: ERR_BOUNTY_INVALID_ESCROW")
			}
			if !validBountyExpiry(bt.DeadlineUnix, bt.GraceSec) {
				return fmt.Errorf("ERR_BOUNTY_INVALID_EXPIRY")
			}
		case "settled", "refunded":
		// Closed records are immutable, including payouts made under older rules.
		default:
			return fmt.Errorf("ERR_BOUNTY_INVALID_STATUS")
		}
	}
	return nil
}

func validBountyExpiry(deadline, grace int64) bool {
	return grace >= 0 && deadline <= math.MaxInt64-grace
}

type bountyPortion struct {
	id        string
	weight    *big.Rat
	remainder *big.Rat
	units     int64
}

// Use the shortest round-trip decimal spelling as the weight, including for
// exponents. Exact rationals avoid overflow and map-order-dependent float sums.
func bountyWeights(bt *CareBounty, shares map[string]float64) ([]bountyPortion, *big.Rat, error) {
	if len(shares) == 0 {
		return nil, nil, fmt.Errorf("ERR_EMPTY_SHARES")
	}
	parts := make([]bountyPortion, 0, len(shares))
	total := new(big.Rat)
	for id, w := range shares {
		if !(w > 0) || math.IsInf(w, 0) {
			return nil, nil, fmt.Errorf("ERR_NON_POSITIVE_SHARE:%s", id)
		}
		if _, ok := bt.Submissions[id]; !ok || id == "" || id == bt.SponsorID {
			return nil, nil, fmt.Errorf("ERR_HELPER_DID_NOT_SUBMIT:%s", id)
		}
		weight, ok := new(big.Rat).SetString(strconv.FormatFloat(w, 'g', -1, 64))
		if !ok {
			return nil, nil, fmt.Errorf("ERR_BOUNTY_WEIGHT")
		}
		parts = append(parts, bountyPortion{id: id, weight: weight})
		total.Add(total, weight)
	}
	return parts, total, nil
}

// Largest remainder method. Since all quotas sum to the exact integer pot,
// the residual is in [0,len(parts)). Break ties by helper ID in byte order.
func allocateBounty(pot int64, parts []bountyPortion, total *big.Rat) {
	ratio := new(big.Rat).Quo(big.NewRat(pot, 1), total)
	left := pot
	for i, p := range parts {
		quota := new(big.Rat).Mul(ratio, p.weight)
		whole := new(big.Int).Quo(quota.Num(), quota.Denom())
		parts[i].units = whole.Int64()
		left -= parts[i].units
		parts[i].remainder = quota.Sub(quota, new(big.Rat).SetInt(whole))
	}
	sort.Slice(parts, func(i, j int) bool {
		if cmp := parts[i].remainder.Cmp(parts[j].remainder); cmp != 0 {
			return cmp > 0
		}
		return parts[i].id < parts[j].id
	})
	for i := int64(0); i < left; i++ {
		parts[i].units++
	}
}
