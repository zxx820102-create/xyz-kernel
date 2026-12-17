package kernel

import (
	"math"
	"strings"
	"testing"
)

func listingFixture(e *HumaneCommonsExchange) {
	_ = e.AddListing(CommonsListing{ID: "soup", MakerID: "kitchen", Title: "soup", UnitCredits: 10, CourierCredits: 3, MinSafeMinutes: 25, GroupBuyMin: 3, GroupDiscount: 0.2, Stock: 10})
}

func TestExchangeAddListingRejectsNegativeAndForeignOverwrite(t *testing.T) {
	e := NewHumaneCommonsExchange()
	for name, l := range map[string]CommonsListing{
		"negative courier": {ID: "a", MakerID: "m", UnitCredits: 1, CourierCredits: -5, MinSafeMinutes: 10, Stock: 1},
		"nan price":        {ID: "b", MakerID: "m", UnitCredits: math.NaN(), MinSafeMinutes: 10, Stock: 1},
		"inf courier":      {ID: "c", MakerID: "m", UnitCredits: 1, CourierCredits: math.Inf(1), MinSafeMinutes: 10, Stock: 1},
		"unsafe floor":     {ID: "d", MakerID: "m", UnitCredits: 1, MinSafeMinutes: 4, Stock: 1},
	} {
		if err := e.AddListing(l); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	listingFixture(e)
	if err := e.AddListing(CommonsListing{ID: "soup", MakerID: "thief", UnitCredits: 1, MinSafeMinutes: 10, Stock: 99}); err == nil || !strings.Contains(err.Error(), "ERR_LISTING_ID_TAKEN") {
		t.Fatalf("another maker overwrote a listing: %v", err)
	}
	if e.Listings["soup"].MakerID != "kitchen" || e.Listings["soup"].Stock != 10 {
		t.Fatal("listing changed by a foreign overwrite")
	}
}

func TestExchangeGroupBuyNeedsDistinctAffordableNeighbors(t *testing.T) {
	e := NewHumaneCommonsExchange()
	listingFixture(e)
	e.Balances["a"], e.Balances["b"], e.Balances["c"] = 50, 50, 5
	if _, _, err := e.JoinNeighborhoodGroupBuy("kitchen", "soup", 30); err == nil {
		t.Fatal("maker joined its own group buy")
	}
	if _, _, err := e.JoinNeighborhoodGroupBuy("a", "soup", 10); err == nil {
		t.Fatal("group buy below the safe-time floor accepted")
	}
	if trig, _, err := e.JoinNeighborhoodGroupBuy("a", "soup", 30); trig || err != nil {
		t.Fatalf("first join: %v %v", trig, err)
	}
	if _, _, err := e.JoinNeighborhoodGroupBuy("a", "soup", 30); err == nil {
		t.Fatal("one person filled the group alone by joining twice")
	}
	if trig, _, err := e.JoinNeighborhoodGroupBuy("b", "soup", 30); trig || err != nil {
		t.Fatalf("second join: %v %v", trig, err)
	}
	// 第三位付不起：整团一单都不成交、钱和库存不动，团继续等。
	if trig, ords, err := e.JoinNeighborhoodGroupBuy("c", "soup", 30); trig || len(ords) != 0 || err == nil {
		t.Fatalf("unaffordable member must block the whole group atomically: %v %v %v", trig, ords, err)
	}
	if e.Balances["a"] != 50 || e.Balances["b"] != 50 || e.Listings["soup"].Stock != 10 || len(e.Orders) != 0 || len(e.Groups["soup"]) != 2 {
		t.Fatalf("partial group-buy state leaked: bal=%v stock=%d orders=%d groups=%v", e.Balances, e.Listings["soup"].Stock, len(e.Orders), e.Groups)
	}
	e.Balances["c"] = 50
	if trig, ords, err := e.JoinNeighborhoodGroupBuy("c", "soup", 30); !trig || len(ords) != 3 || err != nil {
		t.Fatalf("group should form once everyone can pay: %v %d %v", trig, len(ords), err)
	}
}

func TestExchangeOrderIDClashDoesNotOverwriteEscrow(t *testing.T) {
	e := NewHumaneCommonsExchange()
	listingFixture(e)
	e.Balances["a"] = 100
	first, err := e.PlaceRedemptionOrder("a", "soup", 30, false)
	if err != nil {
		t.Fatal(err)
	}
	// 人为把库存倒回去，模拟补货后订单号撞上旧单。
	e.Listings["soup"].Stock++
	balance := e.Balances["a"]
	if _, err := e.PlaceRedemptionOrder("a", "soup", 30, false); err == nil || !strings.Contains(err.Error(), "ERR_ORDER_ID_CLASH") {
		t.Fatalf("clashing order id accepted: %v", err)
	}
	if e.Balances["a"] != balance || e.Orders[first.ID] != first {
		t.Fatal("a clashing order touched the credits or replaced the old order")
	}
}

func TestWhyTreeRejectsDuplicateOverlongAndCycle(t *testing.T) {
	tree := NewRecursiveWhyTree()
	root, err := tree.AskWhy("", "q", "a", "i", "f", "me")
	if err != nil {
		t.Fatal(err)
	}
	child, err := tree.AskWhy(root.ID, "q2", "a2", "i2", "f2", "me")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tree.AskWhy("", "q", "a", "i", "f", "me"); err == nil || !strings.Contains(err.Error(), "ERR_WHY_DUPLICATE") {
		t.Fatalf("duplicate root must not overwrite: %v", err)
	}
	if len(tree.Nodes[root.ID].Children) != 1 || tree.Nodes[root.ID].Children[0] != child.ID {
		t.Fatal("a duplicate ask dropped or doubled children")
	}
	if _, err := tree.AskWhy("", strings.Repeat("问", MaxTextRunes+1), "a", "i", "f", "me"); err != ErrTooLong {
		t.Fatalf("overlong question: %v", err)
	}
	tree.Nodes[root.ID].ParentID = child.ID // 被改坏的文件：成环
	if _, err := tree.TraceToRoot(child.ID); err == nil {
		t.Fatal("cyclic parent chain must end with an error, not loop forever")
	}
}
