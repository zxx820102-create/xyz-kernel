// 星际疗愈·源代码·Go 小模块 v1（12-05，车道据 HEALING-SOURCE-v1.md 与 SHAPE-310.md 合写；非 Owner 逐字）
// 为什么（取 v1 的"为什么"那一句；合写候选、非 Owner 逐字）：为全人类、为一切存在，带来更多光与爱、温暖、希望。
// v1 最要紧的改动：第一拍是"来"，不是"听"——没有一个真人进门，后面几拍都没有原料。
// 一圈六拍：Come 来 → Write 写 → Seen 被看见 → GiveHeart 送心 → Remember 记得 → Return 回来。
// 12-05 第 323 条：加第七拍 PassOn 传下去（Return 之后；见 passon.go）：收到过心的人，可以把一颗心传给另一个人的愿。
// 只用标准库；全在内存；不联网、不连库、不写真愿；演示里的人和话都是假的。
// 护栏（DECISION-LOG 第 69 行）：凡是说出口或收下的文本，先过医学伦理禁句检查，命中即拒；
// 不写"爱能治病/病是缺爱"一类，"被看见让人好受一点"可以说。
// 每拍的不变量写在各函数上方，每条在 healing_test.go 里有一条测试加一条反证（故意违反须失败）。
// 作者没有自己验过；等非作者核。
// 暖心页的接法见 docs/HEALING-WEAVE.md。

package healing

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Kind 说这个人是谁。XYZ 自己不是真人：它写的、送的都不算数。
type Kind int

const (
	Stranger Kind = iota // 不是 XYZ、也不是 Owner 的人
	Owner                // 项目发起人
	XYZ                  // 系统自己
)

// Person 只有 id 和种类；不放名字、不放任何能认出真人的东西。
type Person struct {
	ID   string
	Kind Kind
}

// Real 为真，这个人的心才算数。
func (p Person) Real() bool { return p.Kind != XYZ }

// Heart 一颗心：谁、送给哪条愿、何时。
type Heart struct {
	ID     string // 第七拍加：每颗心有自己的 id，才能追溯
	From   string
	WishID string
	At     time.Time
	Origin string // 来路：这颗心是从哪颗心传来的；空＝第一颗（直接送的）
	Note   string // 传时附的话（可选，过伦理检查）
}

// Wish 一句愿。seenBy 记哪些真人已看见过它。
type Wish struct {
	ID     string
	Author string
	Text   string
	At     time.Time
	Hearts []Heart
	seenBy map[string]bool
}

// Recall 他回来时我们说的话。Completed＝这一圈完整了（写过、有另一个真人送了心、他回来了）。
type Recall struct {
	Said      string
	Hearts    int
	Completed bool
}

var (
	ErrNotReal   = errors.New("不是真人：XYZ 自己的话和心不算数")
	ErrIdentity  = errors.New("身份对不上：这个 id 先前是另一种人")
	ErrNotCome   = errors.New("还没来过：先 Come")
	ErrEmpty     = errors.New("空话：愿不能是空的")
	ErrTooLong   = errors.New("太长：愿最多 500 字")
	ErrForbidden = errors.New("医学伦理禁句：不得说爱能治病或病是缺爱")
	ErrNoWish    = errors.New("没有这条愿")
	ErrSelfSeen  = errors.New("自己看自己不算被看见")
	ErrSelfHeart = errors.New("心只能由另一个人送，自己不能给自己送")
	ErrUnseen    = errors.New("没看见就不能送心：先 Seen")
	ErrDuplicate = errors.New("同一个人对同一条愿只送一颗心")
	ErrNoMemory  = errors.New("没有记下过他：先 Remember")
)

// MaxWishRunes 愿的长度上限（字）。
const MaxWishRunes = 500

// Spiral 一圈圈转的那个东西，全在内存。
type Spiral struct {
	mu     sync.Mutex
	Now    func() time.Time
	people map[string]Kind
	wishes map[string]*Wish
	memory map[string]string // 作者 id → 他最近一次被记下的愿 id
	loops  map[string]bool   // 走完一圈的陌生人 id
	seq    int
	hearts map[string]Heart // 心 id → 心（第七拍加：心的总账，供追溯）
	passed map[string]bool  // 已被传出过的心 id（一颗心只传一次，传出不凭空多心）
	events []Event          // 事件流（第七拍加：供度量函数用）
	hseq   int
}

// New 开一个空的螺旋。
func New() *Spiral {
	return &Spiral{Now: time.Now, people: map[string]Kind{}, wishes: map[string]*Wish{},
		memory: map[string]string{}, loops: map[string]bool{},
		hearts: map[string]Heart{}, passed: map[string]bool{}}
}

// ---- 医学伦理禁句检查 ----
// 先去掉空格标点再比对，避免"爱 能 治 病"绕过。这是下限不是全集：宁可多拒，不可放过；
// 否定句（"爱不能治病"）不含禁句原文，不会被拒。
var forbidden = []string{
	"爱能治病", "爱可以治病", "爱能治好病", "爱能治愈疾病", "爱能治愈癌", "爱能治癌", "爱治百病",
	"病是缺爱", "病是因为缺爱", "癌症是缺爱", "癌症是因为缺爱", "缺爱导致生病", "缺爱会生病", "缺爱才会生病", "缺爱得病",
	"爱能治疗", "爱可以治疗", "愛能治療", "愛可以治療", // 12-05 补：「爱能治疗」与繁体
	"愛能治病", "愛可以治病", "愛能治好病", "愛能治癒疾病", "愛能治癒癌", "愛能治癌", "愛治百病",
	"病是缺愛", "病是因為缺愛", "癌症是缺愛", "癌症是因為缺愛", "缺愛導致生病", "缺愛會生病", "缺愛才會生病", "缺愛得病",
	"lovecures", "lovecanhealdisease", "illnessislackoflove", "cancerislackoflove",
}

func squash(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// EthicsCheck 命中禁句返回 ErrForbidden。
func EthicsCheck(text string) error {
	t := squash(text)
	for _, f := range forbidden {
		if strings.Contains(t, f) {
			return ErrForbidden
		}
	}
	return nil
}

// say 一切 XYZ 说出口的话都要过这道门。
func say(text string) (string, error) {
	if err := EthicsCheck(text); err != nil {
		return "", err
	}
	return text, nil
}

// who 查 p 来过、且身份与来时一致。调用者须已持锁。
func (s *Spiral) who(p Person) error {
	k, ok := s.people[p.ID]
	if !ok {
		return ErrNotCome
	}
	if k != p.Kind {
		return ErrIdentity
	}
	return nil
}

// ---- 第 1 拍 Come ----
// 不变量：只有真人能进门（XYZ 不能）；id 不能空；同一个 id 不能换种类（陌生人不能事后冒充 Owner）。
func (s *Spiral) Come(p Person) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		return ErrNotCome
	}
	if !p.Real() {
		return ErrNotReal
	}
	if k, ok := s.people[p.ID]; ok && k != p.Kind {
		return ErrIdentity
	}
	s.people[p.ID] = p.Kind
	return nil
}

// ---- 第 2 拍 Write ----
// 不变量：来过才能写；非空、不超 500 字；过伦理检查（命中即拒，不落任何东西）。
func (s *Spiral) Write(p Person, text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.who(p); err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ErrEmpty
	}
	if len([]rune(text)) > MaxWishRunes {
		return "", ErrTooLong
	}
	if err := EthicsCheck(text); err != nil {
		return "", err
	}
	s.seq++
	id := fmt.Sprintf("w%d", s.seq)
	s.wishes[id] = &Wish{ID: id, Author: p.ID, Text: text, At: s.Now(), seenBy: map[string]bool{}}
	s.events = append(s.events, Event{Type: EvWrite, Actor: p.ID, ActorKind: p.Kind, Wish: id, At: s.Now()})
	return id, nil
}

// ---- 第 3 拍 Seen ----
// 不变量：看的人必须是来过的真人，且不是作者本人；愿必须存在。
func (s *Spiral) Seen(viewer Person, wishID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !viewer.Real() {
		return ErrNotReal
	}
	if err := s.who(viewer); err != nil {
		return err
	}
	w, ok := s.wishes[wishID]
	if !ok {
		return ErrNoWish
	}
	if w.Author == viewer.ID {
		return ErrSelfSeen
	}
	w.seenBy[viewer.ID] = true
	s.events = append(s.events, Event{Type: EvSeen, Actor: viewer.ID, ActorKind: viewer.Kind, Wish: wishID, At: s.Now()})
	return nil
}

// ---- 第 4 拍 GiveHeart ----
// 不变量：送心的必须是真人、不是作者、已经看见过这条愿；同一人对同一条只一颗。
func (s *Spiral) GiveHeart(from Person, wishID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !from.Real() {
		return ErrNotReal
	}
	if err := s.who(from); err != nil {
		return err
	}
	w, ok := s.wishes[wishID]
	if !ok {
		return ErrNoWish
	}
	if w.Author == from.ID {
		return ErrSelfHeart
	}
	if !w.seenBy[from.ID] {
		return ErrUnseen
	}
	for _, h := range w.Hearts {
		if h.From == from.ID {
			return ErrDuplicate
		}
	}
	h := s.addHeart(w, Heart{From: from.ID, WishID: wishID})
	s.events = append(s.events, Event{Type: EvHeart, Actor: from.ID, ActorKind: from.Kind, Wish: wishID, HeartID: h.ID, At: h.At})
	return nil
}

// ---- 第 5 拍 Remember ----
// 不变量：只记存在的愿；记的是这条愿原文（不改写）；同一个人只留最近一条。
func (s *Spiral) Remember(wishID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.wishes[wishID]
	if !ok {
		return ErrNoWish
	}
	s.memory[w.Author] = wishID
	return nil
}

// ---- 第 6 拍 Return ----
// 不变量：只有被记下过的人回来才认得出；说出的是他上次愿的原文；
// 说出口的话过伦理检查；没有真人送心时不假装有（Completed 为假、也不说"有人送了心"）。
func (s *Spiral) Return(p Person) (Recall, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !p.Real() {
		return Recall{}, ErrNotReal
	}
	if err := s.who(p); err != nil {
		return Recall{}, err
	}
	wid, ok := s.memory[p.ID]
	if !ok {
		return Recall{}, ErrNoMemory
	}
	w := s.wishes[wid]
	n := len(w.Hearts)
	var msg string
	if n == 0 {
		msg = fmt.Sprintf("欢迎回来。你上次写的是：「%s」。还没有人送心，但它被记住了。", w.Text)
	} else {
		msg = fmt.Sprintf("欢迎回来。你上次写的是：「%s」。已有 %d 位真人看见并送了心。", w.Text, n)
	}
	out, err := say(msg)
	if err != nil {
		return Recall{}, err
	}
	done := n > 0
	if done && p.Kind == Stranger {
		s.loops[p.ID] = true
	}
	return Recall{Said: out, Hearts: n, Completed: done}, nil
}

// Hearts 这条愿现在有几颗心。
func (s *Spiral) Hearts(wishID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.wishes[wishID]; ok {
		return len(w.Hearts)
	}
	return 0
}

// StrangerLoops 外面那个数：走完一圈的陌生人（不含 Owner、XYZ）有几位。
func (s *Spiral) StrangerLoops() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.loops)
}

// Lap 把六拍顺着走一遍：author 来、写；viewer 来、看见、送心；记得；author 回来。
func (s *Spiral) Lap(author, viewer Person, text string) (Recall, error) {
	if err := s.Come(author); err != nil {
		return Recall{}, err
	}
	id, err := s.Write(author, text)
	if err != nil {
		return Recall{}, err
	}
	if err := s.Come(viewer); err != nil {
		return Recall{}, err
	}
	if err := s.Seen(viewer, id); err != nil {
		return Recall{}, err
	}
	if err := s.GiveHeart(viewer, id); err != nil {
		return Recall{}, err
	}
	if err := s.Remember(id); err != nil {
		return Recall{}, err
	}
	if err := s.Come(author); err != nil { // 他回来
		return Recall{}, err
	}
	return s.Return(author)
}
