package kernel

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

// Rebuild only the wish involved in this transition. CareNodeState remains
// the durable record; a replayed model event must never mint a receipt.
func warmWrite(s *healing.Spiral, w CareWish) (string, error) {
	owner := healing.Person{ID: w.AuthorID}
	if err := s.Come(owner); err != nil {
		return "", err
	}
	id, err := s.Write(owner, w.Text)
	if err != nil {
		return "", err
	}
	return id, s.Remember(id)
}

func warmHeart(s *healing.Spiral, id, helperID string) error {
	p := healing.Person{ID: helperID}
	if err := s.Come(p); err != nil {
		return err
	}
	if err := s.Seen(p, id); err != nil {
		return err
	}
	return s.GiveHeart(p, id)
}

func warmReturn(s *healing.Spiral, w CareWish) (string, error) {
	id, err := warmWrite(s, w)
	if err != nil {
		return "", err
	}
	if err := warmHeart(s, id, w.OfferBy); err != nil {
		return "", err
	}
	recall, err := s.Return(healing.Person{ID: w.AuthorID})
	if err != nil {
		return "", err
	}
	if !recall.Completed {
		return "", healing.ErrNoHeart
	}
	return s.ReceivedHeart(id, w.OfferBy)
}

// ErrBadChar：文字里有控制字符（换行、回车、制表符除外）或能把后面的字倒过来画的双向覆盖符。
var ErrBadChar = errors.New("ERR_CONTROL_CHAR")

// MaxNameRunes 是署名（作者、帮忙的人）的字数上限。
const MaxNameRunes = 200

// MaxSyncNewWishes 是一次同步最多新收下的愿数；超出的这次不收，下次同步再补（honest 节点会慢慢追平）。
const MaxSyncNewWishes = 500

func badRune(r rune, layoutOK bool) bool {
	if layoutOK && (r == '\n' || r == '\r' || r == '\t') {
		return false
	}
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' ||
		(r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069')
}

func checkChars(s string, layoutOK bool) error {
	for _, r := range s {
		if badRune(r, layoutOK) {
			return ErrBadChar
		}
	}
	if !utf8.ValidString(s) {
		return ErrBadChar
	}
	return nil
}

// checkName 署名可空（空＝用本机显示名），非空要过伦理检查、无控制字符、不超 MaxNameRunes 字。
func checkName(name string) error {
	if utf8.RuneCountInString(name) > MaxNameRunes {
		return ErrTooLong
	}
	if err := checkChars(name, false); err != nil {
		return err
	}
	return healing.EthicsCheck(name)
}

// ValidateWarmWish 是一条愿进门的唯一一道校验：/api/wish（PostWarmWish）和同伴同步（MergeRemoteState）都走它，
// 不许各守各的。顺序：署名 → 控制字符 → 非空、500 字、伦理（healing.Write）→ 2000 字总上限。
func ValidateWarmWish(name, text string) error {
	if err := checkName(name); err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if err := checkChars(text, true); err != nil {
		return err
	}
	if _, err := warmWrite(healing.New(), CareWish{AuthorID: "validate", Text: text}); err != nil {
		return err
	}
	if tooLong(text) {
		return ErrTooLong
	}
	return nil
}

// checkNote 校验互助留言、感谢语：可空，不超 2000 字，无控制字符，过伦理检查。
func checkNote(s string) error {
	if tooLong(s) {
		return ErrTooLong
	}
	if err := checkChars(s, true); err != nil {
		return err
	}
	return healing.EthicsCheck(s)
}

// ValidatePeerWish 校验同伴同步来的一整条愿：正文走 ValidateWarmWish，其余会被展示的文字字段各守各自的上限。
func ValidatePeerWish(w CareWish) error {
	if err := ValidateWarmWish(w.AuthorName, w.Text); err != nil {
		return err
	}
	for _, name := range []string{w.OfferName, w.HelperName} {
		if err := checkName(name); err != nil {
			return err
		}
	}
	for _, note := range []string{w.OfferMessage, w.GratitudeNote} {
		if err := checkNote(note); err != nil {
			return err
		}
	}
	return nil
}

func (n *P2PCareNode) PostWarmWish(name, text string) (CareWish, error) {
	text = strings.TrimSpace(text)
	if err := ValidateWarmWish(name, text); err != nil {
		return CareWish{}, err
	}
	return n.PostWish(name, text)
}

// OfferWarmHelp accepts a source only when its owner explicitly elects
// to pass a confirmed heart onward. Ordinary offers do not spend a heart.
func (n *P2PCareNode) OfferWarmHelp(id, name, msg, source string) (CareWish, error) {
	// 合并 HEAL1 后留言不再经 OfferHelp，TT-03 的字数上限要在这条新入口上同样守住。
	if tooLong(msg) {
		return CareWish{}, ErrTooLong
	}
	if err := healing.EthicsCheck(name); err != nil {
		return CareWish{}, err
	}
	if err := healing.EthicsCheck(msg); err != nil {
		return CareWish{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	w, ok := n.state.Wishes[id]
	if !ok {
		return CareWish{}, fmt.Errorf("ERR_WISH_NOT_FOUND:%s", id)
	}
	if IsDemoWish(w) {
		return CareWish{}, fmt.Errorf("ERR_DEMO_WISH")
	}
	s := healing.New()
	to, err := warmWrite(s, w)
	if err != nil {
		return CareWish{}, err
	}
	helper := "peer-" + name
	if w.AuthorID != n.state.NodeID {
		helper = n.state.NodeID
	}
	if source != "" {
		from := n.state.Wishes[source]
		if err := n.passWarmHeartLocked(s, source, w, to, msg); err != nil {
			return CareWish{}, err
		}
		result, err := n.offerLocked(id, helper, name, msg)
		if err != nil {
			// Both writes share one persisted snapshot. Restore both on failure.
			n.state.Wishes[source] = from
			n.state.Wishes[id] = w
			return CareWish{}, err
		}
		return result, nil
	}
	if err := warmHeart(s, to, helper); err != nil {
		return CareWish{}, err
	}
	return n.offerLocked(id, helper, name, msg)
}

func (n *P2PCareNode) passWarmHeartLocked(s *healing.Spiral, source string, w CareWish, to, msg string) error {
	from, ok := n.state.Wishes[source]
	if !ok || from.AuthorID != n.state.NodeID || from.Status != "confirmed" || from.ReceiptID == "" {
		return healing.ErrNotReceiver
	}
	if from.PassedTo != "" {
		return healing.ErrAlreadyPassed
	}
	if w.Status != "open" || w.OfferBy != "" {
		return healing.ErrDuplicate
	}
	heart, err := warmReturn(s, from)
	if err != nil {
		return err
	}
	p := healing.Person{ID: n.state.NodeID}
	if err := s.Seen(p, to); err != nil {
		return err
	}
	if _, err := s.PassOn(p, heart, to, msg); err != nil {
		return err
	}
	from.PassedTo = w.ID
	from.Clock++
	n.state.Wishes[source] = from
	return nil
}

func (n *P2PCareNode) ConfirmWarmCare(id, thanks string) (CareWish, error) {
	return n.ConfirmWarmOffer(id, thanks, nil)
}

// ConfirmWarmOffer signs only the author's selected response. Legacy callers
// can omit the choice for single responses. Restore the full list on failure.
func (n *P2PCareNode) ConfirmWarmOffer(id, thanks string, choice *CareOffer) (CareWish, error) {
	if err := healing.EthicsCheck(thanks); err != nil {
		return CareWish{}, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	w, ok := n.state.Wishes[id]
	if !ok || w.Status != "offered" {
		if ok && choice != nil && w.primaryOffer() != *choice {
			return CareWish{}, ErrCareOfferChoice
		}
		return n.confirmLocked(id, n.state.NodeID, thanks)
	}
	selected, err := w.chooseOffer(choice)
	if err != nil {
		return CareWish{}, err
	}
	if _, err := warmReturn(healing.New(), selected); err != nil {
		return CareWish{}, err
	}
	n.state.Wishes[id] = selected
	result, err := n.confirmLocked(id, n.state.NodeID, thanks)
	if err != nil {
		n.state.Wishes[id] = w
	}
	return result, err
}

// StrangerSelfLoops 是只读取数：用节点已落盘的愿与心重放出一条 healing.Spiral 事件流，
// 再数“不靠系统推、陌生人自己走完 写→被看见→收到心→传下去”的人（healing.StrangerSelfLoops）。
// 重放不改节点状态、不写盘、不发新的收据；哪一步重放不上（例如旧文字过不了现在的伦理检查）就跳过，
// 宁可少数，不虚报——这是疗愈核心度量，数字只许偏低、不许偏高。
func (n *P2PCareNode) StrangerSelfLoops() int {
	n.mu.RLock()
	self := n.state.NodeID
	wishes := make([]CareWish, 0, len(n.state.Wishes))
	for _, w := range n.state.Wishes {
		wishes = append(wishes, w)
	}
	n.mu.RUnlock()
	sort.Slice(wishes, func(i, j int) bool {
		if wishes[i].CreatedAt != wishes[j].CreatedAt {
			return wishes[i].CreatedAt < wishes[j].CreatedAt
		}
		return wishes[i].ID < wishes[j].ID
	})
	s := healing.New()
	sid := make(map[string]string, len(wishes)) // 节点愿号 → Spiral 愿号
	for _, w := range wishes {
		if id, err := warmWrite(s, w); err == nil {
			sid[w.ID] = id
		}
	}
	passedTo := map[string]bool{} // 被“传下去”点名的目标愿：它收到的心就是传来的那颗，不是直接送的
	for _, w := range wishes {
		if w.PassedTo != "" {
			passedTo[w.PassedTo] = true
		}
	}
	for _, w := range wishes {
		if id, ok := sid[w.ID]; ok && w.OfferBy != "" && !passedTo[w.ID] && (w.Status == "offered" || w.Status == "confirmed") {
			_ = warmHeart(s, id, w.OfferBy)
		}
	}
	for _, w := range wishes {
		from, to := sid[w.ID], sid[w.PassedTo]
		// “传下去”这一步只认本机作者、已确认、有收据的来源愿：MergeRemoteState 对对端愿整条照收，
		// 对端伪造的“传下去”记录不许刷高这个数（只许偏低）。
		if w.PassedTo == "" || from == "" || to == "" || w.AuthorID != self || w.Status != "confirmed" || w.ReceiptID == "" {
			continue
		}
		heart, err := s.ReceivedHeart(from, w.OfferBy)
		if err != nil {
			continue
		}
		p := healing.Person{ID: w.AuthorID}
		if s.Seen(p, to) != nil {
			continue
		}
		_, _ = s.PassOn(p, heart, to, "")
	}
	return healing.StrangerSelfLoops(s.Events())
}
