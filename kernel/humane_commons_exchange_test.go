package kernel

import (
	"math"
	"testing"
)

func TestHumaneCommonsExchangeRedeemCareCreditsSafeCourierAndGroupBuy(t *testing.T) {
	ex := NewHumaneCommonsExchange()
	// Alice earned 50 Care Credits by helping neighbors; Bob & Carol also earned credits!
	ex.Balances["alice"] = 50.0
	ex.Balances["bob"] = 50.0
	ex.Balances["carol"] = 50.0

	// Local community kitchen offers warm organic meals redeemable directly for Care Credits
	err := ex.AddListing(CommonsListing{
		ID: "meal-warm-soup", MakerID: "kitchen-auntie", Title: "Warm Nourishing Soup & Bread",
		UnitCredits: 10.0, CourierCredits: 3.0, MinSafeMinutes: 25,
		GroupBuyMin: 3, GroupDiscount: 0.20, Stock: 10,
	})
	if err != nil {
		t.Fatalf("AddListing: %v", err)
	}

	// 1. Humane Safety Floor: demanding an unsafe 10-min rush MUST be rejected!
	if _, err := ex.PlaceRedemptionOrder("alice", "meal-warm-soup", 10, false); err == nil {
		t.Fatalf("expected ERR_UNSAFE_COURIER_DEADLINE for 10m < 25m floor")
	}

	// 2. Normal 3-Party Zero-Fee Escrow Redemption (Alice -> Kitchen + Safe Rider)
	ord, err := ex.PlaceRedemptionOrder("alice", "meal-warm-soup", 30, false)
	if err != nil || ex.Balances["alice"] != 37.0 {
		t.Fatalf("PlaceRedemptionOrder failed: err=%v bal=%.2f", err, ex.Balances["alice"])
	}
	if err := ex.AcceptCourierDelivery(ord.ID, "rider-li"); err != nil {
		t.Fatalf("AcceptCourierDelivery: %v", err)
	}
	// Non-recipient cannot confirm!
	if err := ex.ConfirmDelivery(ord.ID, "rider-li"); err == nil {
		t.Fatalf("expected ERR_ONLY_RECIPIENT_MAY_CONFIRM_DELIVERY")
	}
	if err := ex.ConfirmDelivery(ord.ID, "alice"); err != nil {
		t.Fatalf("ConfirmDelivery: %v", err)
	}
	// 0% platform cut: 100% of 13 credits went cleanly to maker (10) + rider (3)!
	if ex.Balances["kitchen-auntie"] != 10.0 || ex.Balances["rider-li"] != 3.0 {
		t.Fatalf("zero-fee split mismatch: maker=%.2f rider=%.2f", ex.Balances["kitchen-auntie"], ex.Balances["rider-li"])
	}

	// 3. Neighborhood Group-Buy (Pinduoduo wisdom): 3 neighbors pool -> 20% discount automatically!
	t1, _, _ := ex.JoinNeighborhoodGroupBuy("alice", "meal-warm-soup", 30)
	t2, _, _ := ex.JoinNeighborhoodGroupBuy("bob", "meal-warm-soup", 30)
	t3, groupOrders, err := ex.JoinNeighborhoodGroupBuy("carol", "meal-warm-soup", 30)
	if err != nil || t1 || t2 || !t3 || len(groupOrders) != 3 {
		t.Fatalf("group buy trigger failed: t=(%v,%v,%v) n=%d err=%v", t1, t2, t3, len(groupOrders), err)
	}
	if math.Abs(groupOrders[0].MakerEscrow-8.0) > 1e-6 {
		t.Fatalf("expected 20%% group discount (10 -> 8.0), got %.2f", groupOrders[0].MakerEscrow)
	}

	t.Logf("HUMANE COMMONS EXCHANGE: 0%% platform cut (Maker=10.0 Rider=3.0) | UnsafeRush=BLOCKED | GroupBuy(3 neighbors)=8.0 credits (-20%%)")
}
