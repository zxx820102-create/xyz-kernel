// 第七拍 PassOn 传下去（12-05 Owner 第 323 条「把传下去这一拍写进源代码」；车道据 PASS-ON-323 卡写，非 Owner 逐字；作者没有自己验过）。
// Return 之后：收到过心的人，可以把一颗心传给另一个人的愿。它是邀请，不是义务。
// 六条不变量（每条在 passon_test.go 里先有反证测试）：
//  1 只有真人本人能传：传的人必须是这颗心所在愿的作者（收到者），且是真人；系统/XYZ/他人代传一律报错。
//  2 不能传给自己的愿；同一人不能对同一条愿传两次。
//  3 不凭空多心：新心记着来路（Origin），能一路 Trace 回第一颗；一颗收到的心只传一次；
//    心不回到链上同一条愿；也不传回直接送你这颗心的那一位（链上更早的人可以回敬，12-05 主窗放宽）。
//  4 可以不传：不传不扣东西、没有任何状态变化；Invitation 的话不含催促。
//  5 附的话过伦理检查，禁句一律拦，拦住时不落任何东西。
//  6 度量 StrangerSelfLoops：给事件流，数不靠系统推、陌生人自己走完 写→被看见→收到心→传下去 的人。

package healing

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// 事件类型。
type EventType string

const (
	EvWrite  EventType = "write"
	EvSeen   EventType = "seen"
	EvHeart  EventType = "heart"
	EvPassOn EventType = "passon"
)

// Event 事件流里的一条。Pushed＝这一步是系统推的（不是本人自己走的）；Spiral 自己记的事件永远不是推的。
type Event struct {
	Type      EventType
	Actor     string
	ActorKind Kind
	Wish      string // 被写／被看／收到心／被传入的那条愿
	HeartID   string // 新落下的那颗心（heart、passon 事件）
	Origin    string // passon：传的是哪颗心
	Pushed    bool
	At        time.Time
}

var (
	ErrNoHeart       = errors.New("没有这颗心")
	ErrNotReceiver   = errors.New("只有收到这颗心的本人能传，不能代传")
	ErrSelfPass      = errors.New("不能把心传给自己的愿")
	ErrPassTwice     = errors.New("同一个人不能对同一条愿传两次")
	ErrAlreadyPassed = errors.New("这颗心已经传出过一次，传出不凭空多心")
	ErrCycle         = errors.New("心的来路成环：不能传回链上已有的愿")
	ErrBackToGiver   = errors.New("这颗心是 TA 直接送你的；想回敬可以直接送 TA 一颗心")
	ErrNoteTooLong   = errors.New("传时附的话最多 200 字")
)

// MaxNoteRunes 传时附的话的长度上限（字）。
const MaxNoteRunes = 200

// addHeart 在愿 w 上落一颗心并记入总账。调用者须已持锁。
func (s *Spiral) addHeart(w *Wish, h Heart) Heart {
	s.hseq++
	h.ID = fmt.Sprintf("h%d", s.hseq)
	h.At = s.Now()
	w.Hearts = append(w.Hearts, h)
	s.hearts[h.ID] = h
	return h
}

// traceLocked 从心 id 顺着 Origin 往回走到第一颗；链上重复出现同一颗心就报 ErrCycle。调用者须已持锁。
func (s *Spiral) traceLocked(id string) ([]Heart, error) {
	var chain []Heart
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return nil, ErrCycle
		}
		seen[id] = true
		h, ok := s.hearts[id]
		if !ok {
			return nil, ErrNoHeart
		}
		chain = append(chain, h)
		id = h.Origin
	}
	return chain, nil
}

// Trace 返回心 id 的来路：第 0 项是它自己，最后一项是第一颗（Origin 为空）。
func (s *Spiral) Trace(id string) ([]Heart, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.traceLocked(id)
}

// ReceivedHeart selects a specific origin without depending on event order.
func (s *Spiral) ReceivedHeart(wishID, from string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.wishes[wishID]
	if !ok {
		return "", ErrNoWish
	}
	for _, h := range w.Hearts {
		if h.From == from {
			return h.ID, nil
		}
	}
	return "", ErrNoHeart
}

// ---- 第 7 拍 PassOn ----
// by 把自己收到的心 heartID 传给别人的愿 toWishID，note 是可选的话。成功返回新心的 id。
func (s *Spiral) PassOn(by Person, heartID, toWishID, note string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 1 只有真人本人
	if !by.Real() {
		return "", ErrNotReal
	}
	if err := s.who(by); err != nil {
		return "", err
	}
	src, ok := s.hearts[heartID]
	if !ok {
		return "", ErrNoHeart
	}
	srcWish, ok := s.wishes[src.WishID]
	if !ok || srcWish.Author != by.ID {
		return "", ErrNotReceiver
	}
	// 2 目的地
	to, ok := s.wishes[toWishID]
	if !ok {
		return "", ErrNoWish
	}
	if to.Author == by.ID {
		return "", ErrSelfPass
	}
	// 5 附的话
	note = strings.TrimSpace(note)
	if len([]rune(note)) > MaxNoteRunes {
		return "", ErrNoteTooLong
	}
	if err := EthicsCheck(note); err != nil {
		return "", err
	}
	// 同送心的规矩：传进去的也是一颗心，先要看见过那条愿
	if !to.seenBy[by.ID] {
		return "", ErrUnseen
	}
	for _, h := range to.Hearts {
		if h.From == by.ID {
			if h.Origin != "" {
				return "", ErrPassTwice
			}
			return "", ErrDuplicate
		}
	}
	if err := s.checkOrigin(heartID, to); err != nil {
		return "", err
	}
	nh := s.addHeart(to, Heart{From: by.ID, WishID: toWishID, Origin: heartID, Note: note})
	s.passed[heartID] = true
	s.events = append(s.events, Event{Type: EvPassOn, Actor: by.ID, ActorKind: by.Kind, Wish: toWishID, HeartID: nh.ID, Origin: heartID, At: nh.At})
	return nh.ID, nil
}

// checkOrigin runs under the spiral lock, before consuming the source.
func (s *Spiral) checkOrigin(heartID string, to *Wish) error {
	// 3 不凭空多心；链上不许有环
	if s.passed[heartID] {
		return ErrAlreadyPassed
	}
	chain, err := s.traceLocked(heartID)
	if err != nil {
		return err // 断链报 ErrNoHeart、指针环报 ErrCycle，不一律说成环
	}
	// 只拦直接送你这颗心的那一位（防一来一回刷圈）；链上更早的人可以回敬
	if chain[0].From == to.Author {
		return ErrBackToGiver
	}
	// 心不回到链上同一条愿
	for _, h := range chain {
		if h.WishID == to.ID {
			return ErrCycle
		}
	}
	return nil
}

// Invitation 对收到过这颗心的本人说一句邀请：可以传，也可以不传。只读，不改任何状态；话里不催。
func (s *Spiral) Invitation(by Person, heartID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !by.Real() {
		return "", ErrNotReal
	}
	if err := s.who(by); err != nil {
		return "", err
	}
	h, ok := s.hearts[heartID]
	if !ok {
		return "", ErrNoHeart
	}
	if w, ok := s.wishes[h.WishID]; !ok || w.Author != by.ID {
		return "", ErrNotReceiver
	}
	return say("你收到了一颗心。若你愿意，可以把一颗心传给另一个人的愿；不传也很好，这颗心一直是你的。")
}

// Events 事件流的副本。
func (s *Spiral) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Event(nil), s.events...)
}

// StrangerSelfLoops 度量：事件流里，不靠系统推、陌生人自己走完 写→被看见→收到心→传下去 的人数。
// 一个人算数须同时满足（事件先后按流里的顺序）：他是 Stranger 且自己写了愿（非推）；
// 另一个真人（非 XYZ、非本人）看见了这条愿（非推）；另一个真人（非 XYZ、非本人）送了心（非推）；
// 他自己把这颗心传给了别人的愿（非推、目标愿的作者不是他、该愿确有来历）。同一个人只数一次。
func StrangerSelfLoops(evs []Event) int {
	author := map[string]string{}     // 愿 → 作者（任何非 XYZ 的人写的都记，用来认目标愿的来历）
	strangerWish := map[string]bool{} // 愿 → 是陌生人写的（只有这样的愿的圈才计数）
	heartWish := map[string]string{}  // 心 → 落在哪条愿
	heartOK := map[string]bool{}      // 心 → 是否是合格的"收到的心"（真人、非本人、在被看见之后）
	seen := map[string]bool{}         // 愿 → 已有另一个真人看见
	loops := map[string]bool{}
	for _, e := range evs {
		if e.Pushed {
			continue // 系统推的一步不算，也不让它为后面的步骤铺路
		}
		switch e.Type {
		case EvWrite:
			if e.ActorKind != XYZ && e.Wish != "" {
				author[e.Wish] = e.Actor
				strangerWish[e.Wish] = e.ActorKind == Stranger
			}
		case EvSeen:
			if a, ok := author[e.Wish]; ok && e.ActorKind != XYZ && e.Actor != a {
				seen[e.Wish] = true
			}
		case EvHeart:
			heartWish[e.HeartID] = e.Wish
			if a, ok := author[e.Wish]; ok && seen[e.Wish] && e.ActorKind != XYZ && e.Actor != a {
				heartOK[e.HeartID] = true
			}
		case EvPassOn:
			heartWish[e.HeartID] = e.Wish
			if e.ActorKind == XYZ {
				continue
			}
			w := heartWish[e.Origin]
			ta, known := author[e.Wish] // 目标愿要有写的来历、且不是传的人自己的
			if heartOK[e.Origin] && strangerWish[w] && author[w] == e.Actor && known && ta != e.Actor {
				loops[e.Actor] = true
			}
			if known && ta != e.Actor {
				heartOK[e.HeartID] = true // 传进来的也是另一个真人给的心：下一位收到者可以接着传
			}
		}
	}
	return len(loops)
}
