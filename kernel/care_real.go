package kernel

import (
	"crypto/ed25519"
	"encoding/hex"
)

// 真实互助与演示愿的判定。这些规则单独放一个文件：积分、温暖指数、同步出口都靠它们。

// careReceiptMessage is the exact text the wish-maker signs when confirming.
func careReceiptMessage(id, offerBy, note string) []byte {
	return []byte("care-confirmed|" + id + "|" + offerBy + "|" + note)
}

// isPeerNodeID reports whether s looks like a node id: 16 lowercase hex digits (pub[:8]).
func isPeerNodeID(s string) bool {
	if len(s) != 16 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ReceiptVerified reports whether w carries a confirmation signed by its maker:
// hex(author_pub[:8]) must equal AuthorID and the signature must cover id|offer_by|note.
func (w CareWish) ReceiptVerified() bool {
	if w.Status != "confirmed" || w.OfferBy == "" || w.FulfilledBy != w.OfferBy {
		return false
	}
	pub, err := hex.DecodeString(w.AuthorPub)
	if err != nil || len(pub) != ed25519.PublicKeySize || hex.EncodeToString(pub[:8]) != w.AuthorID {
		return false
	}
	sig, err := hex.DecodeString(w.ReceiptSig)
	if err != nil || len(sig) != ed25519.SignatureSize || hex.EncodeToString(sig[:8]) != w.ReceiptID {
		return false
	}
	if ed25519.Verify(ed25519.PublicKey(pub), careConfirmMsgV2(w.ID, w.OfferBy, w.HelperName, w.GratitudeNote), sig) {
		return true
	}
	return ed25519.Verify(ed25519.PublicKey(pub), careReceiptMessage(w.ID, w.OfferBy, w.GratitudeNote), sig)
}

// RealHelp is the only thing that counts as confirmed mutual aid: the maker signed a receipt
// and the helper is a different node. A same-machine proxy helper ("peer-*", "helper-*")
// or the maker's own node never counts.
func RealHelp(w CareWish) bool {
	return w.ReceiptVerified() && isPeerNodeID(w.OfferBy) && w.OfferBy != w.AuthorID
}

// legacyDemoTexts are the two sample wishes older builds wrote into every new library as if
// they were real. They are recognised by exact author and text so they can be kept local.
var legacyDemoTexts = map[string]string{
	"最近连续加班有点累，希望能收到一句温暖的鼓励，也祝读到这句话的人今晚睡个好觉。":    "远方的朋友",
	"正在给家里的老人整理一份清晰易懂的手机防诈骗图文指南，欢迎有经验的朋友补充一条建议。": "小林",
}

// IsDemoWish reports whether w is one of the old built-in sample wishes.
func IsDemoWish(w CareWish) bool {
	name, ok := legacyDemoTexts[w.Text]
	return ok && w.AuthorName == name
}

// syncSnapshot is what leaves this node: the snapshot minus sample wishes.
func (n *P2PCareNode) syncSnapshot() CareNodeState {
	snap, _ := n.Snapshot()
	for id, w := range snap.Wishes {
		if IsDemoWish(w) {
			delete(snap.Wishes, id)
		}
	}
	return snap
}

// ID is this node's id (hex of the first 8 bytes of its public key).
func (n *P2PCareNode) ID() string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.state.NodeID
}

// Wish returns one wish by id.
func (n *P2PCareNode) Wish(id string) (CareWish, bool) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	w, ok := n.state.Wishes[id]
	return w, ok
}
