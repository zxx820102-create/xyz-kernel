package kernel

import (
	"fmt"
	"sort"
)

// 同伴同步的合并逻辑（从 p2p_care_node.go 拆出，让单文件不过大）。

// A peer can offer help on an open local wish, but cannot write on the
// author's behalf. Apply just the offer, using the author's own clock.
func mergeLocalOffer(local, peer CareWish) CareWish {
	if local.Status == "offered" && peer.Status == "offered" && local.Clock == peer.Clock {
		return joinCareOffers(local, peer)
	}
	if local.Status == "open" && peer.Status == "offered" && peer.Clock > local.Clock &&
		peer.OfferBy != "" && peer.OfferBy != local.AuthorID {
		local.Status = "offered"
		local.OfferBy, local.OfferName, local.OfferMessage = peer.OfferBy, peer.OfferName, peer.OfferMessage
		local.OtherOffers = peer.OtherOffers
		local.Clock++
	}
	return local
}

// PassedTo is a single destination per source. Union the spent sources
// independently of the clock, retaining the first recorded destination.
// 已确认（本机核过或自己确认的）是终态：同伴发来的非确认版本不能用更大的时钟把它改回去，只并 PassedTo；
// 反过来，核过签名的确认可以越过本地未确认的版本（不看时钟）。两边都已确认时按时钟取新的（传心 PassedTo 会让时钟前进）。
func mergePeerWish(local, peer CareWish) CareWish {
	passed := local.PassedTo
	if passed == "" {
		passed = peer.PassedTo
	}
	if local.Status == "confirmed" && peer.Status != "confirmed" {
		local.PassedTo = passed
		return local
	}
	if peer.Status == "confirmed" && local.Status != "confirmed" {
		// 能走到这里的"已确认"已经过了作者签名核验：不看时钟直接取，免得之前伪造的高时钟把真确认永久挡住
		local = peer
		local.PassedTo = passed
		return local
	}
	if local.Status == "offered" && peer.Status == "offered" && local.Clock == peer.Clock {
		local = joinCareOffers(local, peer)
	} else if peer.Clock > local.Clock || (peer.Clock == local.Clock && peer.FulfilledBy != "" && local.FulfilledBy == "") {
		local = peer
	}
	local.PassedTo = passed
	return local
}

// MergeRemoteState merges peer replicas without replacing locally authored wishes.
func (n *P2PCareNode) MergeRemoteState(remote CareNodeState) int {
	changed, _, _ := n.MergeRemoteStateErr(remote)
	return changed
}

// MergeRemoteStateChecked 同 MergeRemoteState，另返回被拒的愿数。
func (n *P2PCareNode) MergeRemoteStateChecked(remote CareNodeState) (changed, rejected int) {
	changed, rejected, _ = n.MergeRemoteStateErr(remote)
	return changed, rejected
}

// MergeRemoteStateErr 是同伴同步合并的主体，另返回写盘错误（前缀 ErrCarePersist）。
// 同伴来的每条愿先过 ValidatePeerWish（与 /api/wish 同一道校验）；一次最多新收 MaxSyncNewWishes 条，
// 按 id 排序取，超出的这次不收。再核：Clock 不许超出本机已有值 MaxPeerClockAhead（新愿同样），
// author_pub 要对得上 AuthorID，"已确认"要有作者签名，核不过的降级。
// 同伴报的 TimebankCredits 和 LoveIndex 不并入：本机第一次核过一条别人的确认时，自己记一次
// （积分固定 1.0，不信同伴报的 TimebankStake；温暖指数 +0.68，与本机自己确认时一致）。
// 写盘失败时内存整体回滚，返回 changed=0 与错误，不留幽灵愿。
func (n *P2PCareNode) MergeRemoteStateErr(remote CareNodeState) (changed, rejected int, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	u := n.beginMergeUndo()
	ids := make([]string, 0, len(remote.Wishes))
	for id := range remote.Wishes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	added := 0
	for _, id := range ids {
		rw := remote.Wishes[id]
		lw, exists := n.state.Wishes[id]
		if id == "" || rw.ID != id || (exists && lw.AuthorID != rw.AuthorID) || IsDemoWish(rw) {
			continue
		}
		if rw.AuthorID == n.state.NodeID && !exists {
			continue
		}
		if !exists && added >= MaxSyncNewWishes {
			rejected++
			continue
		}
		wasConfirmed := rw.Status == "confirmed"
		rw, verifiedNew, ok := n.screenPeerWish(rw, lw, exists)
		if !ok {
			rejected++
			continue
		}
		if wasConfirmed && rw.Status != "confirmed" {
			rejected++ // 核不过的"已确认"已降级，计入被拒数
		}
		if rw.AuthorID == n.state.NodeID {
			rw = mergeLocalOffer(lw, rw)
			verifiedNew = false // 自己的愿只信自己的确认，同伴来的确认不适用
		} else if exists {
			rw = mergePeerWish(lw, rw)
		}
		if exists && rw == lw {
			continue
		}
		u.note(id, lw, exists)
		n.state.Wishes[id] = rw
		changed++
		if !exists {
			added++
		}
		if verifiedNew && rw.Status == "confirmed" {
			n.creditVerifiedConfirmation(rw)
		}
	}
	if changed > 0 {
		if perr := n.persistLocked(); perr != nil {
			n.rollbackMerge(u)
			return 0, rejected, fmt.Errorf("%w: %w", ErrCarePersist, perr)
		}
	}
	return changed, rejected, nil
}

// screenPeerWish 对一条同伴来的愿做合并前的全部核验。ok=false 表示整条拒收；
// 核不过的"已确认"返回降级后的愿（Status 为 offered/open），verifiedNew 表示这是本机第一次核过的确认。
func (n *P2PCareNode) screenPeerWish(rw, lw CareWish, exists bool) (out CareWish, verifiedNew, ok bool) {
	if ValidatePeerWish(rw) != nil || !authorPubOK(rw) || !validCareOffers(rw) {
		return rw, false, false
	}
	if exists && lw.AuthorPub != "" && rw.AuthorPub != "" && lw.AuthorPub != rw.AuthorPub {
		return rw, false, false
	}
	base := uint64(0)
	if exists {
		base = lw.Clock
	}
	if rw.Clock > base+MaxPeerClockAhead {
		return rw, false, false
	}
	if exists && RealHelp(lw) && !(RealHelp(rw) && rw.ReceiptSig == lw.ReceiptSig) {
		return rw, false, false
	}
	if rw.Status != "confirmed" {
		return rw, false, true
	}
	if rw.AuthorID == n.state.NodeID {
		// 自己的愿只信自己的确认（已在本机状态里）；同伴来的"已确认"一律不适用
		return rw, false, false
	}
	if level := verifyCareConfirmed(rw); level > 0 {
		// 只有 v2 签名（helper_name 也签过）才按名字记积分
		return rw, level == 2 && !(exists && lw.Status == "confirmed"), true
	}
	return downgradeUnverified(rw), false, true
}

// mergeUndo 记下一次合并改动前的状态，写盘失败时整体回滚。
type mergeUndo struct {
	wishes  map[string]mergeUndoWish
	love    float64
	credits map[string]float64
}

type mergeUndoWish struct {
	w       CareWish
	existed bool
}

func (n *P2PCareNode) beginMergeUndo() *mergeUndo {
	u := &mergeUndo{wishes: map[string]mergeUndoWish{}, love: n.state.LoveIndex, credits: make(map[string]float64, len(n.state.TimebankCredits))}
	for k, v := range n.state.TimebankCredits {
		u.credits[k] = v
	}
	return u
}

func (u *mergeUndo) note(id string, w CareWish, existed bool) {
	if _, seen := u.wishes[id]; !seen {
		u.wishes[id] = mergeUndoWish{w, existed}
	}
}

func (n *P2PCareNode) rollbackMerge(u *mergeUndo) {
	for id, o := range u.wishes {
		if o.existed {
			n.state.Wishes[id] = o.w
		} else {
			delete(n.state.Wishes, id)
		}
	}
	n.state.LoveIndex = u.love
	n.state.TimebankCredits = u.credits
}

// creditVerifiedConfirmation：本机第一次核过一条别人的确认时，自己记一次积分与温暖指数
// （积分固定 1.0，不信同伴报的 TimebankStake；温暖指数 +0.68，与本机自己确认时一致）。
func (n *P2PCareNode) creditVerifiedConfirmation(w CareWish) {
	if !RealHelp(w) {
		return
	}
	n.state.TimebankCredits[w.OfferBy] += 1.0
	n.state.LoveIndex += 0.68
}
