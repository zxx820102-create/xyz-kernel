package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 暖心页的两块“邻里”能力：邻里交换与拼单（HumaneCommonsExchange，docs/GOOD-FIRST-TASKS B2）、
// 层层问为什么（RecursiveWhyTree，B3）。两块都落盘到数据目录下各自的新文件，不碰已有文件的格式。
//
// 关怀积分不是真钱：不能充值、不能提现、不能兑成现金，只是邻里之间互相记的一笔“谢谢”。
// 下面所有的名字（下单人、骑手、确认人）只是邻里名册里的称呼，不是登录身份——真正的门是
// 本机口令（local_guard）；“只有收件人能确认收货”是在账上核名字：确认人必须正是这张单的下单人。
const (
	exchangeFile = "exchange.json"
	whyTreeFile  = "why_tree.json"

	warmStarterCredits  = 50.0 // 新名字第一次下单时记入的起步关怀积分（演示用，不是真钱）
	maxExchangeNames    = 256  // 名册上限：防止造无数名字白拿起步积分
	maxExchangeListings = 200
	maxExchangeOrders   = 2000
	maxExchangeStock    = 10000
	maxCommonsCredits   = 1e6
	maxWhyNodes         = 5000
	maxWhyDepth         = 64
	maxWarmNameRunes    = 40
	maxListingTitle     = 80
	maxGroupBuyMin      = 50
	maxGuildMessages    = 1000
)

const exchangeCreditsNote = "关怀积分不是真钱：不能充值、提现或兑成现金，只记邻里之间的一份心意。"

// warmName 把邻里名册里的称呼收拾干净：去首尾空白、1–40 个字、不含控制字符。
func warmName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(s)
	if n == 0 || n > maxWarmNameRunes || !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}

type warmCommons struct {
	node *core.P2PCareNode

	exMu     sync.Mutex
	exPath   string
	exchange *core.HumaneCommonsExchange

	whyMu   sync.Mutex
	whyPath string
	why     *core.RecursiveWhyTree
}

func newWarmCommons(dataDir string, node *core.P2PCareNode) (*warmCommons, error) {
	c := &warmCommons{node: node, exPath: filepath.Join(dataDir, exchangeFile), whyPath: filepath.Join(dataDir, whyTreeFile)}
	ex, err := core.LoadStateJSON(c.exPath, func(e *core.HumaneCommonsExchange) bool {
		normalizeExchange(e)
		for _, v := range e.Balances {
			if !finiteNonNegative(v) {
				return false
			}
		}
		for k, l := range e.Listings {
			if l == nil || l.ID != k {
				return false
			}
		}
		for k, o := range e.Orders {
			if o == nil || o.ID != k {
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if ex == nil {
		ex = core.NewHumaneCommonsExchange()
	}
	c.exchange = ex
	tree, err := core.LoadStateJSON(c.whyPath, validWhyTree)
	if err != nil {
		return nil, err
	}
	if tree == nil {
		tree = core.NewRecursiveWhyTree()
	}
	c.why = tree
	return c, nil
}

func finiteNonNegative(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }

func normalizeExchange(e *core.HumaneCommonsExchange) {
	if e.Balances == nil {
		e.Balances = map[string]float64{}
	}
	if e.Listings == nil {
		e.Listings = map[string]*core.CommonsListing{}
	}
	if e.Orders == nil {
		e.Orders = map[string]*core.HumaneOrder{}
	}
	if e.Groups == nil {
		e.Groups = map[string][]string{}
	}
}

// validWhyTree 只收结构自洽的树：键等于节点号、父节点在、深度逐层加一（所以不会成环）、子节点都在。
func validWhyTree(t *core.RecursiveWhyTree) bool {
	if t.Nodes == nil {
		t.Nodes = map[string]*core.WhyNode{}
	}
	for k, n := range t.Nodes {
		if n == nil || n.ID != k || n.Depth < 0 || n.Depth > maxWhyDepth {
			return false
		}
		if n.ParentID == "" {
			if n.Depth != 0 {
				return false
			}
		} else if p, ok := t.Nodes[n.ParentID]; !ok || p == nil || n.Depth != p.Depth+1 {
			return false
		}
		for _, ch := range n.Children {
			if t.Nodes[ch] == nil {
				return false
			}
		}
	}
	return true
}

// 暂存修改：先改副本、存盘成功再换上。存盘失败就丢掉副本，内存和磁盘始终是同一份。
func cloneJSON[T any](src *T, fix func(*T)) *T {
	raw, _ := json.Marshal(src)
	var dst T
	_ = json.Unmarshal(raw, &dst)
	if fix != nil {
		fix(&dst)
	}
	return &dst
}

func writeWarmJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func exchangeStatus(err error) int {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "ERR_ONLY_RECIPIENT_MAY_CONFIRM_DELIVERY"):
		return http.StatusForbidden
	case strings.HasPrefix(msg, "ERR_LISTING_UNAVAILABLE"), strings.HasPrefix(msg, "ERR_ORDER_NOT_READY"),
		strings.HasPrefix(msg, "ERR_ORDER_NOT_IN_TRANSIT"), strings.HasPrefix(msg, "ERR_LISTING_ID_TAKEN"),
		strings.HasPrefix(msg, "ERR_ORDER_ID_CLASH"), strings.HasPrefix(msg, "ERR_ALREADY_IN_GROUP_BUY"):
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

// mutateExchange 在锁里对副本做一次修改并存盘；name 不为空时若是新名字就记入起步积分（受名册上限管着）。
func (c *warmCommons) mutateExchange(w http.ResponseWriter, starter string, fn func(*core.HumaneCommonsExchange) (any, error)) {
	c.exMu.Lock()
	defer c.exMu.Unlock()
	next := cloneJSON(c.exchange, normalizeExchange)
	if starter != "" {
		if _, known := next.Balances[starter]; !known {
			if len(next.Balances) >= maxExchangeNames {
				http.Error(w, "邻里名册已满，暂时不能加新名字", http.StatusTooManyRequests)
				return
			}
			next.Balances[starter] = warmStarterCredits
		}
	}
	out, err := fn(next)
	if err != nil {
		http.Error(w, err.Error(), exchangeStatus(err))
		return
	}
	if sErr := saveWarmJSON(c.exPath, next); sErr != nil {
		http.Error(w, "写盘失败，这次没有保存："+sErr.Error(), http.StatusInternalServerError)
		return
	}
	c.exchange = next
	writeWarmJSON(w, out)
}

func (c *warmCommons) registerExchange(mux *http.ServeMux) {
	mux.HandleFunc("/api/exchange/list", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Title          string  `json:"title"`
			UnitCredits    float64 `json:"unit_credits"`
			CourierCredits float64 `json:"courier_credits"`
			MinSafeMinutes int     `json:"min_safe_minutes"`
			GroupBuyMin    int     `json:"group_buy_min"`
			GroupDiscount  float64 `json:"group_discount"`
			Stock          int     `json:"stock"`
		}
		title := ""
		if json.NewDecoder(r.Body).Decode(&req) == nil {
			title = strings.TrimSpace(req.Title)
		}
		if n := utf8.RuneCountInString(title); n == 0 || n > maxListingTitle || strings.ContainsFunc(title, unicode.IsControl) ||
			!finiteNonNegative(req.UnitCredits) || req.UnitCredits > maxCommonsCredits ||
			!finiteNonNegative(req.CourierCredits) || req.CourierCredits > maxCommonsCredits ||
			req.Stock > maxExchangeStock || req.GroupBuyMin > maxGroupBuyMin || req.GroupBuyMin == 1 ||
			!finiteNonNegative(req.GroupDiscount) || req.GroupDiscount >= 0.8 {
			http.Error(w, "请填写物品名、积分、库存与安全时限", http.StatusBadRequest)
			return
		}
		const maker = "我"
		sum := sha256.Sum256([]byte("xyz-listing|" + maker + "|" + title))
		id := "L" + hex.EncodeToString(sum[:6])
		c.mutateExchange(w, "", func(e *core.HumaneCommonsExchange) (any, error) {
			if len(e.Listings) >= maxExchangeListings {
				return nil, errors.New("ERR_LISTING_BOOK_FULL")
			}
			if _, taken := e.Listings[id]; taken {
				return nil, errors.New("ERR_LISTING_ID_TAKEN:" + id)
			}
			l := core.CommonsListing{ID: id, MakerID: maker, Title: title, UnitCredits: req.UnitCredits, CourierCredits: req.CourierCredits,
				MinSafeMinutes: req.MinSafeMinutes, GroupBuyMin: req.GroupBuyMin, GroupDiscount: req.GroupDiscount, Stock: req.Stock}
			if err := e.AddListing(l); err != nil {
				return nil, err
			}
			return e.Listings[id], nil
		})
	})

	mux.HandleFunc("/api/exchange/order", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Requester string `json:"requester"`
			ListingID string `json:"listing_id"`
			Minutes   int    `json:"minutes"`
		}
		ok := json.NewDecoder(r.Body).Decode(&req) == nil
		who, nameOK := warmName(req.Requester)
		if !ok || !nameOK || req.ListingID == "" {
			http.Error(w, "请填下单人和物品编号", http.StatusBadRequest)
			return
		}
		c.mutateExchange(w, who, func(e *core.HumaneCommonsExchange) (any, error) {
			if len(e.Orders) >= maxExchangeOrders {
				return nil, errors.New("ERR_ORDER_BOOK_FULL")
			}
			// 拼单折扣只走 groupbuy 路由；这里永远不接受客户端说“我有折扣”。
			return e.PlaceRedemptionOrder(who, req.ListingID, req.Minutes, false)
		})
	})

	mux.HandleFunc("/api/exchange/accept", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OrderID string `json:"order_id"`
			Courier string `json:"courier"`
		}
		ok := json.NewDecoder(r.Body).Decode(&req) == nil
		who, nameOK := warmName(req.Courier)
		if !ok || !nameOK || req.OrderID == "" {
			http.Error(w, "请填订单号和骑手", http.StatusBadRequest)
			return
		}
		c.mutateExchange(w, "", func(e *core.HumaneCommonsExchange) (any, error) {
			if err := e.AcceptCourierDelivery(req.OrderID, who); err != nil {
				return nil, err
			}
			return e.Orders[req.OrderID], nil
		})
	})

	mux.HandleFunc("/api/exchange/confirm", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			OrderID   string `json:"order_id"`
			Confirmer string `json:"confirmer"`
		}
		ok := json.NewDecoder(r.Body).Decode(&req) == nil
		who, nameOK := warmName(req.Confirmer)
		if !ok || !nameOK || req.OrderID == "" {
			http.Error(w, "请填订单号和确认人", http.StatusBadRequest)
			return
		}
		c.mutateExchange(w, "", func(e *core.HumaneCommonsExchange) (any, error) {
			if err := e.ConfirmDelivery(req.OrderID, who); err != nil {
				return nil, err
			}
			return e.Orders[req.OrderID], nil
		})
	})

	mux.HandleFunc("/api/exchange/groupbuy", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Requester string `json:"requester"`
			ListingID string `json:"listing_id"`
			Minutes   int    `json:"minutes"`
		}
		ok := json.NewDecoder(r.Body).Decode(&req) == nil
		who, nameOK := warmName(req.Requester)
		if !ok || !nameOK || req.ListingID == "" {
			http.Error(w, "请填拼单人和物品编号", http.StatusBadRequest)
			return
		}
		c.mutateExchange(w, who, func(e *core.HumaneCommonsExchange) (any, error) {
			if len(e.Orders) >= maxExchangeOrders-maxGroupBuyMin {
				return nil, errors.New("ERR_ORDER_BOOK_FULL")
			}
			triggered, orders, err := e.JoinNeighborhoodGroupBuy(who, req.ListingID, req.Minutes)
			if err != nil {
				return nil, err
			}
			return map[string]any{"triggered": triggered, "orders": orders}, nil
		})
	})
}

func (c *warmCommons) registerWhy(mux *http.ServeMux) {
	mux.HandleFunc("/api/why/ask", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ParentID     string `json:"parent_id"`
			Question     string `json:"question"`
			Answer       string `json:"answer"`
			HowToImprove string `json:"how_to_improve"`
			Falsifier    string `json:"falsifier"`
			Author       string `json:"author"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "请写下问题、回答和证伪条件", http.StatusBadRequest)
			return
		}
		author := "我"
		if strings.TrimSpace(req.Author) != "" {
			a, ok := warmName(req.Author)
			if !ok {
				http.Error(w, "署名不合规：1–40 个字，不含控制字符", http.StatusBadRequest)
				return
			}
			author = a
		}
		q, a, imp, f := strings.TrimSpace(req.Question), strings.TrimSpace(req.Answer), strings.TrimSpace(req.HowToImprove), strings.TrimSpace(req.Falsifier)
		c.whyMu.Lock()
		defer c.whyMu.Unlock()
		if len(c.why.Nodes) >= maxWhyNodes {
			http.Error(w, "问题树已满", http.StatusTooManyRequests)
			return
		}
		if p, ok := c.why.Nodes[req.ParentID]; req.ParentID != "" && ok && p.Depth+1 > maxWhyDepth {
			http.Error(w, "已经问到最深一层", http.StatusBadRequest)
			return
		}
		next := cloneJSON(c.why, func(t *core.RecursiveWhyTree) { validWhyTree(t) })
		nd, err := next.AskWhy(req.ParentID, q, a, imp, f, author)
		if err != nil {
			switch {
			case strings.HasPrefix(err.Error(), "ERR_WHY_PARENT_NOT_FOUND"):
				http.Error(w, err.Error(), http.StatusNotFound)
			case strings.HasPrefix(err.Error(), "ERR_WHY_DUPLICATE"):
				http.Error(w, err.Error(), http.StatusConflict)
			default:
				warmWriteError(w, err)
			}
			return
		}
		if sErr := saveWarmJSON(c.whyPath, next); sErr != nil {
			http.Error(w, "写盘失败，这次没有保存："+sErr.Error(), http.StatusInternalServerError)
			return
		}
		c.why = next
		writeWarmJSON(w, nd)
	})

	mux.HandleFunc("/api/why/trace", func(w http.ResponseWriter, r *http.Request) {
		c.whyMu.Lock()
		chain, err := c.why.TraceToRoot(r.URL.Query().Get("id"))
		c.whyMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeWarmJSON(w, map[string]any{"chain": chain, "depth": len(chain)})
	})
}

// stateFields 是 /api/state 里新增的只读字段。
func (c *warmCommons) stateFields() map[string]any {
	c.exMu.Lock()
	listings := make([]*core.CommonsListing, 0, len(c.exchange.Listings))
	for _, l := range c.exchange.Listings {
		cp := *l
		listings = append(listings, &cp)
	}
	orders := make([]*core.HumaneOrder, 0, len(c.exchange.Orders))
	for _, o := range c.exchange.Orders {
		cp := *o
		orders = append(orders, &cp)
	}
	balances := make(map[string]float64, len(c.exchange.Balances))
	for k, v := range c.exchange.Balances {
		balances[k] = v
	}
	c.exMu.Unlock()
	sort.Slice(listings, func(i, j int) bool { return listings[i].ID < listings[j].ID })
	sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })
	c.whyMu.Lock()
	whyCount := len(c.why.Nodes)
	c.whyMu.Unlock()
	return map[string]any{
		"exchange_listings":   listings,
		"exchange_orders":     orders,
		"exchange_balances":   balances,
		"exchange_note":       exchangeCreditsNote,
		"why_nodes":           whyCount,
		"stranger_self_loops": c.node.StrangerSelfLoops(),
	}
}
