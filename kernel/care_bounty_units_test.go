package kernel

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"
)

func newSplitExample(t *testing.T, amount float64, helpers ...string) (*CareBountyBook, *CareBounty) {
	t.Helper()
	b := NewCareBountyBook()
	b.Credit("sponsor", amount)
	bt, err := b.PostBounty("sponsor", "task", amount, 1, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range helpers {
		if err := b.SubmitWork(bt.ID, name, "entry", 2); err != nil {
			t.Fatal(err)
		}
	}
	return b, bt
}

func TestBountyThreeWayConservation(t *testing.T) {
	for _, auto := range []bool{false, true} {
		b, bt := newSplitExample(t, 1, "c", "b", "a")
		if auto {
			if status, err := b.ResolveExpired(bt.ID, 13); err != nil || status != "settled_anti_ghost" {
				t.Fatal(status, err)
			}
		} else {
			if _, err := b.AwardSplit(bt.ID, "sponsor", map[string]float64{"b": 1, "a": 1, "c": 1}); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("auto=%v split=%v", auto, bt.Payouts)
		if !reflect.DeepEqual(bt.Payouts, map[string]float64{"a": 0.3334, "b": 0.3333, "c": 0.3333}) {
			t.Errorf("missing remainder or invalid precision")
		}
	}
}

func TestBountyDuplicateCannotOverwrite(t *testing.T) {
	b := NewCareBountyBook()
	b.Credit("s", 3)
	first, err := b.PostBounty("s", "same", 1, 0, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.PostBounty("s", "same", 1, 0, 10, 1); err == nil || b.Balances["s"] != 2 || b.Bounties[first.ID] != first {
		t.Fatalf("retry changed escrow or balance: %v %v", b.Balances, err)
	}
}

func TestBountyDecimalCycles(t *testing.T) {
	b := NewCareBountyBook()
	b.Credit("s", 0.3)
	for i := 0; i < 3; i++ {
		if _, err := b.PostBounty("s", fmt.Sprint(i), 0.1, 1, 2, 0); err != nil {
			t.Fatal(err)
		}
	}
	if b.Balances["s"] != 0 {
		t.Fatal(b.Balances)
	}
	for k := range b.Bounties {
		if _, err := b.ResolveExpired(k, 3); err != nil {
			t.Fatal(err)
		}
	}
	if b.Balances["s"] != 0.3 {
		t.Fatal(b.Balances)
	}
}

func TestBountyMinUnitAndRestart(t *testing.T) {
	b, bt := newSplitExample(t, 0.0001, "张", "王", "李")
	winners, err := b.AwardSplit(bt.ID, "sponsor", map[string]float64{"王": .3, "张": .1, "李": .2})
	if err != nil || winners["王"] != .0001 || winners["张"] != 0 || winners["李"] != 0 {
		t.Fatal(winners, err)
	}
	winners["王"] = 0
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var copy CareBountyBook
	if err = json.Unmarshal(raw, &copy); err != nil {
		t.Fatal(err)
	}
	if copy.Bounties[bt.ID].Payouts["王"] != .0001 || copy.Balances["王"] != .0001 {
		t.Fatal("lost payout")
	}
	if _, err = copy.AwardSplit(bt.ID, "sponsor", map[string]float64{"王": 1}); err == nil {
		t.Fatal("double payment")
	}
	if status, err := copy.ResolveExpired(bt.ID, 13); err != nil || status != "settled" || copy.Balances["王"] != .0001 {
		t.Fatal("retry changed award", status, err)
	}
}

func TestBountyRejectInvalidUnitsAndWeights(t *testing.T) {
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 0, math.MaxFloat64, 0.00001, 0.12345} {
		b, bt := newSplitExample(t, 1, "a", "b")
		b.Credit("other", invalid)
		if b.Balances["other"] != 0 {
			t.Fatalf("accepted invalid credit: %v", invalid)
		}
		b.Credit("other", 2)
		if _, err := b.PostBounty("other", "invalid", invalid, 1, 10, 1); err == nil || b.Balances["other"] != 2 {
			t.Fatalf("invalid amount %v", invalid)
		}
		if invalid <= 0 || math.IsNaN(invalid) || math.IsInf(invalid, 0) {
			if _, err := b.AwardSplit(bt.ID, "sponsor", map[string]float64{"a": 1, "b": invalid}); err == nil || bt.Status != "open" || b.Balances["a"] != 0 {
				t.Fatalf("partial settlement %v", invalid)
			}
		}
	}
}

func TestBountyOutstandingBalancesAndEscrow(t *testing.T) {
	b := NewCareBountyBook()
	if err := b.CreditChecked("s", 100); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		var sum int64
		for _, v := range b.Balances {
			sum += int64(math.Round(v * 10000))
		}
		for _, bt := range b.Bounties {
			if bt.Status == "open" {
				sum += int64(math.Round(bt.EscrowAmount * 10000))
			}
		}
		if sum != 1000000 {
			t.Fatalf("available + open = %d units", sum)
		}
	}
	for i := 1; i <= 100; i++ {
		bt, err := b.PostBounty("s", fmt.Sprint(i), float64(i)/10000, 0, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		check()
		if i%3 != 0 {
			for _, k := range []string{"a", "b", "c"} {
				if err := b.SubmitWork(bt.ID, k, "help", 1); err != nil {
					t.Fatal(err)
				}
			}
		}
		switch i % 3 {
		case 0, 1:
			_, err = b.ResolveExpired(bt.ID, 3)
		case 2:
			_, err = b.AwardSplit(bt.ID, "s", map[string]float64{"a": .01, "b": .02, "c": .03})
		}
		if err != nil {
			t.Fatal(err)
		}
		check()
	}
}

func TestBountyExactWeightsOrderAndExtremes(t *testing.T) {
	cases := []struct {
		pot     float64
		weights []float64
		want    map[string]float64
	}{
		{.0003, []float64{.1, .2, .3}, map[string]float64{"a": .0001, "b": .0001, "c": .0001}},
		{1, []float64{math.MaxFloat64, math.MaxFloat64, math.SmallestNonzeroFloat64}, map[string]float64{"a": .5, "b": .5, "c": 0}},
		{1, []float64{math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64}, map[string]float64{"a": .3334, "b": .3333, "c": .3333}},
	}
	for _, tc := range cases {
		for _, sequence := range []string{"abc", "acb", "bac", "bca", "cab", "cba"} {
			b, bt := newSplitExample(t, tc.pot, "a", "b", "c")
			shares := map[string]float64{}
			for _, r := range sequence {
				shares[string(r)] = tc.weights[r-'a']
			}
			got, err := b.AwardSplit(bt.ID, "sponsor", shares)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("order=%s got %v err=%v", sequence, got, err)
			}
		}
	}
}

func TestBountyOverflowNeverPartial(t *testing.T) {
	b, bt := newSplitExample(t, 1, "a", "z")
	cap := bountyAmount(maxBountyUnits)
	if err := b.CreditChecked("z", cap); err != nil {
		t.Fatal(err)
	}
	if err := b.CreditChecked("z", .0001); err == nil {
		t.Fatal("credit overflow")
	}
	if _, err := b.AwardSplit(bt.ID, "sponsor", map[string]float64{"a": 1, "z": 1}); err == nil {
		t.Fatal("award overflow")
	}
	if _, err := b.ResolveExpired(bt.ID, 13); err == nil {
		t.Fatal("automatic award overflow")
	}
	if b.Balances["a"] != 0 || b.Balances["z"] != cap || bt.Status != "open" || bt.Payouts != nil {
		t.Fatal("partial payout")
	}
	if _, err := b.PostBounty("z", "negative", 1, 1, 2, -1); err == nil {
		t.Fatal("negative grace")
	}
	if _, err := b.PostBounty("z", "overflow", 1, 1, math.MaxInt64, 1); err == nil {
		t.Fatal("deadline overflow")
	}
	if b.Balances["z"] != cap {
		t.Fatal("charged invalid bounty")
	}
	refund, empty := newSplitExample(t, .0001)
	refund.Credit("sponsor", cap)
	if _, err := refund.ResolveExpired(empty.ID, 13); err == nil || empty.Status != "open" || refund.Balances["sponsor"] != cap {
		t.Fatal("refund overflow")
	}
	for i := maxBountyUnits - 1000; i <= maxBountyUnits; i++ {
		n, err := bountyUnits(bountyAmount(i))
		if err != nil || n != i {
			t.Fatal("precision bound", i, n, err)
		}
	}
}

func TestBountyRestoredValidation(t *testing.T) {
	if (&CareBountyBook{}).CheckBountyBook() == nil {
		t.Fatal("nil maps")
	}
	b, bt := newSplitExample(t, 1, "a")
	if _, err := b.AwardSplit(bt.ID, "sponsor", map[string]float64{}); err == nil {
		t.Fatal("empty shares")
	}
	if _, err := b.AwardSplit(bt.ID, "sponsor", map[string]float64{"a": 1, "missing": 1}); err == nil {
		t.Fatal("invalid helper")
	}
	for _, broken := range []*CareBounty{nil, {ID: "wrong", SponsorID: "s"}, {ID: bt.ID, SponsorID: "s", Status: "unknown"}, {ID: bt.ID, SponsorID: "s", Status: "open", EscrowAmount: 1, GraceSec: -1}, {ID: bt.ID, SponsorID: "s", Status: "open", EscrowAmount: .00001}} {
		b.Bounties[bt.ID] = broken
		if b.CheckBountyBook() == nil {
			t.Fatalf("accepted %+v", broken)
		}
	}
	b.Bounties[bt.ID] = bt
	if err := b.CheckBountyBook(); err != nil {
		t.Fatal(err)
	}
	b.Balances["a"] = 1.0 / 3
	if b.CheckBountyBook() == nil {
		t.Fatal("legacy reconciliation required")
	}
}
