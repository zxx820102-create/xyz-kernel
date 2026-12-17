package kernel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
)

// CommonsListing represents a real physical good or local service (meal, book, ride, repair, produce)
// redeemable directly with Care Credits — closing the real-world value loop!
type CommonsListing struct {
	ID             string  `json:"id"`
	MakerID        string  `json:"maker_id"`
	Title          string  `json:"title"`
	UnitCredits    float64 `json:"unit_credits"`
	CourierCredits float64 `json:"courier_credits"`
	MinSafeMinutes int     `json:"min_safe_minutes"` // Humane floor: never squeeze couriers with unsafe deadlines!
	GroupBuyMin    int     `json:"group_buy_min"`    // >=2 enables Pinduoduo-style neighborhood group discount
	GroupDiscount  float64 `json:"group_discount"`   // e.g., 0.20 = 20% off when group threshold reached
	Stock          int     `json:"stock"`
}

// HumaneOrder is a 0%-platform-fee, 3-party escrowed real-world exchange (Requester <-> Maker <-> Courier).
type HumaneOrder struct {
	ID            string  `json:"id"`
	ListingID     string  `json:"listing_id"`
	RequesterID   string  `json:"requester_id"`
	MakerID       string  `json:"maker_id"`
	CourierID     string  `json:"courier_id,omitempty"`
	MakerEscrow   float64 `json:"maker_escrow"`
	CourierEscrow float64 `json:"courier_escrow"`
	PromisedMin   int     `json:"promised_min"`
	Status        string  `json:"status"` // "escrowed", "in_transit", "delivered"
}

// HumaneCommonsExchange fuses the best mechanisms of local delivery, e-commerce escrow, and group-buy
// while healing their flaws: 0% platform rent, safe-speed courier protection, and Care Credit redemption.
type HumaneCommonsExchange struct {
	Balances map[string]float64
	Listings map[string]*CommonsListing
	Orders   map[string]*HumaneOrder
	Groups   map[string][]string // listingID -> requesterIDs waiting in neighborhood group-buy
}

func NewHumaneCommonsExchange() *HumaneCommonsExchange {
	return &HumaneCommonsExchange{
		Balances: make(map[string]float64),
		Listings: make(map[string]*CommonsListing),
		Orders:   make(map[string]*HumaneOrder),
		Groups:   make(map[string][]string),
	}
}

func (e *HumaneCommonsExchange) AddListing(l CommonsListing) error {
	if l.ID == "" || l.MakerID == "" || l.UnitCredits <= 0 || l.Stock <= 0 || l.MinSafeMinutes < 5 {
		return fmt.Errorf("ERR_INVALID_LISTING_OR_UNSAFE_TIME_FLOOR")
	}
	// 积分不能是负数或非有限数：负的快递费会让下单人少付、骑手倒扣。
	if !finiteCredits(l.UnitCredits) || !finiteCredits(l.CourierCredits) || l.CourierCredits < 0 ||
		math.IsNaN(l.GroupDiscount) || l.GroupDiscount < 0 || l.GroupBuyMin < 0 {
		return fmt.Errorf("ERR_INVALID_LISTING_CREDITS")
	}
	// 同一个编号不许被别的人顶掉（顶掉就改了别人的库存和价格）。
	if old, ok := e.Listings[l.ID]; ok && old.MakerID != l.MakerID {
		return fmt.Errorf("ERR_LISTING_ID_TAKEN:%s", l.ID)
	}
	cp := l
	e.Listings[l.ID] = &cp
	return nil
}

// PlaceRedemptionOrder locks Care Credits in 3-party escrow (0% platform cut!) and enforces
// the humane safe-speed time floor so couriers/drivers are never forced to speed.
func (e *HumaneCommonsExchange) PlaceRedemptionOrder(requesterID, listingID string, requestedMinutes int, groupDiscounted bool) (*HumaneOrder, error) {
	l, ok := e.Listings[listingID]
	if !ok || l.Stock <= 0 {
		return nil, fmt.Errorf("ERR_LISTING_UNAVAILABLE:%s", listingID)
	}
	if requesterID == "" || requesterID == l.MakerID {
		return nil, fmt.Errorf("ERR_INVALID_REQUESTER")
	}
	if requestedMinutes < l.MinSafeMinutes {
		return nil, fmt.Errorf("ERR_UNSAFE_COURIER_DEADLINE: requested=%dm floor=%dm", requestedMinutes, l.MinSafeMinutes)
	}
	makerCost, total := orderCost(l, groupDiscounted)
	if e.Balances[requesterID] < total {
		return nil, fmt.Errorf("ERR_INSUFFICIENT_CARE_CREDITS: have=%.2f need=%.2f", e.Balances[requesterID], total)
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("xyz-ord|%s|%s|%d", requesterID, listingID, l.Stock-1)))
	orderID := hex.EncodeToString(sum[:8])
	// 补货后库存数会重复，订单号可能撞上旧单；撞了就拒绝，不能盖掉别人已托管的积分。
	if _, clash := e.Orders[orderID]; clash {
		return nil, fmt.Errorf("ERR_ORDER_ID_CLASH:%s", orderID)
	}
	e.Balances[requesterID] -= total
	l.Stock--

	ord := &HumaneOrder{
		ID:            orderID,
		ListingID:     listingID,
		RequesterID:   requesterID,
		MakerID:       l.MakerID,
		MakerEscrow:   makerCost,
		CourierEscrow: l.CourierCredits,
		PromisedMin:   requestedMinutes,
		Status:        "escrowed",
	}
	e.Orders[ord.ID] = ord
	return ord, nil
}

// orderCost 返回给 Maker 的托管额和下单人总共要付的积分（含快递费）。
func orderCost(l *CommonsListing, groupDiscounted bool) (makerCost, total float64) {
	makerCost = l.UnitCredits
	if groupDiscounted && l.GroupDiscount > 0 && l.GroupDiscount < 0.8 {
		makerCost = math.Round(makerCost*(1.0-l.GroupDiscount)*100) / 100
	}
	return makerCost, makerCost + l.CourierCredits
}

func finiteCredits(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// AcceptCourierDelivery assigns an independent local courier/rider to carry the item safely.
func (e *HumaneCommonsExchange) AcceptCourierDelivery(orderID, courierID string) error {
	ord, ok := e.Orders[orderID]
	if !ok || ord.Status != "escrowed" {
		return fmt.Errorf("ERR_ORDER_NOT_READY")
	}
	if courierID == "" || courierID == ord.RequesterID {
		return fmt.Errorf("ERR_INVALID_COURIER")
	}
	ord.CourierID = courierID
	ord.Status = "in_transit"
	return nil
}

// ConfirmDelivery releases 100% of escrowed Care Credits directly to Maker + Courier (0% platform cut!)
// ONLY when the real recipient confirms physical receipt.
func (e *HumaneCommonsExchange) ConfirmDelivery(orderID, confirmerID string) error {
	ord, ok := e.Orders[orderID]
	if !ok || ord.Status != "in_transit" {
		return fmt.Errorf("ERR_ORDER_NOT_IN_TRANSIT")
	}
	if confirmerID != ord.RequesterID {
		return fmt.Errorf("ERR_ONLY_RECIPIENT_MAY_CONFIRM_DELIVERY")
	}
	e.Balances[ord.MakerID] += ord.MakerEscrow
	e.Balances[ord.CourierID] += ord.CourierEscrow
	ord.Status = "delivered"
	return nil
}

// JoinNeighborhoodGroupBuy pools neighbors together; once len >= GroupBuyMin, all participants
// automatically place discounted orders and share one efficient neighborhood delivery!
func (e *HumaneCommonsExchange) JoinNeighborhoodGroupBuy(requesterID, listingID string, safeMinutes int) (triggered bool, orders []*HumaneOrder, err error) {
	l, ok := e.Listings[listingID]
	if !ok || l.GroupBuyMin < 2 {
		return false, nil, fmt.Errorf("ERR_GROUP_BUY_UNAVAILABLE")
	}
	if requesterID == "" || requesterID == l.MakerID {
		return false, nil, fmt.Errorf("ERR_INVALID_REQUESTER")
	}
	if safeMinutes < l.MinSafeMinutes {
		return false, nil, fmt.Errorf("ERR_UNSAFE_COURIER_DEADLINE: requested=%dm floor=%dm", safeMinutes, l.MinSafeMinutes)
	}
	// 同一个人不能自己凑满一团：拼单要的是不同的邻居。
	for _, m := range e.Groups[listingID] {
		if m == requesterID {
			return false, nil, fmt.Errorf("ERR_ALREADY_IN_GROUP_BUY")
		}
	}
	members := append(append([]string(nil), e.Groups[listingID]...), requesterID)
	if len(members) < l.GroupBuyMin {
		e.Groups[listingID] = members
		return false, nil, nil
	}
	// 成团前先核全员的库存与积分：要么全部成交，要么一单都不动，团继续等。
	_, total := orderCost(l, true)
	if l.Stock < len(members) {
		return false, nil, fmt.Errorf("ERR_LISTING_UNAVAILABLE:%s", listingID)
	}
	for _, m := range members {
		if e.Balances[m] < total {
			return false, nil, fmt.Errorf("ERR_INSUFFICIENT_CARE_CREDITS: member=%s have=%.2f need=%.2f", m, e.Balances[m], total)
		}
	}
	e.Groups[listingID] = nil
	for _, m := range members {
		ord, oErr := e.PlaceRedemptionOrder(m, listingID, safeMinutes, true)
		if oErr != nil {
			return true, orders, oErr
		}
		orders = append(orders, ord)
	}
	return true, orders, nil
}
