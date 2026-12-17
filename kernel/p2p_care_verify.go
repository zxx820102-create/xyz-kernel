package kernel

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
)

// 同伴同步的信任边界（A2CODE 第 3 件）：
//   - "已确认"只认作者本人的 Ed25519 签名：v2 签名覆盖 id、offer_by、helper_name、note（积分记在谁名下也签了；旧 v1 不含 helper_name，只认状态不记积分），
//     公钥前 8 字节必须等于 AuthorID，ReceiptID 必须是签名的前 8 字节；核不过的降级为 offered。
//   - 同伴报的积分和温暖指数一律不并入；本机只在"第一次核过一条别人的确认"时自己记一次。
//   - 同伴的 Clock 最多比本机已有的大 MaxPeerClockAhead；新愿的 Clock 也不许超过它。

// MaxPeerClockAhead 是同伴愿的 Clock 相对本机最多能超前的步数（一次互助只前进 2～3 步，1024 是宽松窗口）。
const MaxPeerClockAhead = 1024

// careConfirmMsgV2 是现在确认签名覆盖的原文：把积分记在谁名下（helper_name）也签进去，
// 转发的同伴改不了；各字段用 JSON 数组编码，不会因分隔符产生歧义。必须与 confirmLocked 签的一致。
func careConfirmMsgV2(id, offerBy, helperName, note string) []byte {
	raw, _ := json.Marshal([]string{id, offerBy, helperName, note})
	return append([]byte("care-confirmed-v2|"), raw...)
}

// careConfirmMsgV1 是旧版本确认签名的原文（没有 helper_name）。只用来认旧确认的状态，不据此按名字记积分。
func careConfirmMsgV1(id, offerBy, note string) []byte {
	return []byte("care-confirmed|" + id + "|" + offerBy + "|" + note)
}

// verifyCareConfirmed 核一条"已确认"的愿：作者公钥、签名、回执号三者对得上。
// 返回 2＝v2 签名（helper_name 也签过，可以按它记积分）；1＝旧 v1 签名（状态可信，helper_name 不可信，不记积分）；0＝核不过。
func verifyCareConfirmed(w CareWish) int {
	if w.Status != "confirmed" || w.OfferBy == "" || w.FulfilledBy != w.OfferBy {
		return 0
	}
	pub, err := hex.DecodeString(w.AuthorPub)
	if err != nil || len(pub) != ed25519.PublicKeySize || hex.EncodeToString(pub[:8]) != w.AuthorID {
		return 0
	}
	sig, err := hex.DecodeString(w.ReceiptSig)
	if err != nil || len(sig) != ed25519.SignatureSize || hex.EncodeToString(sig[:8]) != w.ReceiptID {
		return 0
	}
	pk := ed25519.PublicKey(pub)
	if ed25519.Verify(pk, careConfirmMsgV2(w.ID, w.OfferBy, w.HelperName, w.GratitudeNote), sig) {
		return 2
	}
	if ed25519.Verify(pk, careConfirmMsgV1(w.ID, w.OfferBy, w.GratitudeNote), sig) {
		return 1
	}
	return 0
}

// downgradeUnverified 把核不过的"已确认"降级：有人提出帮助就算 offered，否则 open；清掉回执与帮助者署名。
func downgradeUnverified(w CareWish) CareWish {
	if w.OfferBy != "" {
		w.Status = "offered"
	} else {
		w.Status = "open"
	}
	w.FulfilledBy, w.HelperName, w.GratitudeNote, w.ReceiptID, w.ReceiptSig = "", "", "", "", ""
	return w
}

// authorPubOK：愿里带了 author_pub 时，公钥前 8 字节必须等于 AuthorID（没带不要求，旧愿都没有）。
func authorPubOK(w CareWish) bool {
	if w.AuthorPub == "" {
		return true
	}
	pub, err := hex.DecodeString(w.AuthorPub)
	return err == nil && len(pub) == ed25519.PublicKeySize && hex.EncodeToString(pub[:8]) == w.AuthorID
}

// signedForExport 给本机自己作者的"已确认"愿补出对外用的签名与公钥（只改传出去的副本，不改本机状态）：
// 旧版本确认过的愿没有 receipt_sig，而 Ed25519 签名是确定性的，用本机私钥对同一原文重签，
// 只有结果的前 8 字节与已存的 ReceiptID 一致才补。
func (n *P2PCareNode) signedForExport(w CareWish) CareWish {
	if w.Status != "confirmed" || w.AuthorID != n.state.NodeID || w.ReceiptSig != "" || w.OfferBy == "" {
		return w
	}
	sig := ed25519.Sign(n.priv, careConfirmMsgV1(w.ID, w.OfferBy, w.GratitudeNote))
	if hex.EncodeToString(sig[:8]) != w.ReceiptID {
		return w
	}
	w.AuthorPub = hex.EncodeToString(n.pub)
	w.ReceiptSig = hex.EncodeToString(sig)
	return w
}
