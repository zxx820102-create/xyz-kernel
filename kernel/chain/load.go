// Package chain reads frozen COSMOS-TIME tables. It never looks up a live source.
package chain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Header = "seg\tkey\tfrom\tto\twhat\thow\tmya\tscale\tpage\trevid\tgrade\t机械核\t非作者判\t判词理由\t收否\t原句"
const Algorithm = "chain-v1"

type Key struct {
	Seg string `json:"seg"`
	Key string `json:"key"`
}

var root = Key{"Z0", "Z0-1"}
var control = Key{"Z0", "Z0-2"}

type row struct {
	id                         Key
	raw                        string
	fields                     []string
	from, to                   string
	included, pending, analogy bool
	u, v                       int
}

type Table struct {
	rows                  []row
	labels                []string
	root                  int
	srcSHA, projectionSHA string
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func space(r rune) bool    { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }
func trim(s string) string { return strings.TrimFunc(s, space) }
func width(r rune) rune {
	if r == 0x3000 {
		return ' '
	}
	if r >= 0xff01 && r <= 0xff5e {
		return r - 0xfee0
	}
	return r
}

// Python re's \s includes the four information separators as well as Unicode whitespace.
const ws = `[\p{Z}\x09-\x0d\x1c-\x1f\x85]`

var editorial = regexp.MustCompile(`^(?:原页(?:称|说|写|提到)|(?:原句|原文)(?:` + ws + `|:|称|说|写|提到|为)|编者注` + ws + `*:)`)

func opening(s string) int {
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func normalize(s string) string {
	s = trim(strings.Map(width, s))
	for strings.HasSuffix(s, ")") {
		i := opening(s)
		if i < 0 {
			break
		}
		prefix := strings.TrimRightFunc(s[:i], space)
		if prefix == "" || !editorial.MatchString(strings.TrimLeftFunc(s[i+1:len(s)-1], space)) {
			break
		}
		s = prefix
	}
	return s
}

// Included is the single 收录 judgement shared by Load and recall: a row counts
// only when its 收否 column starts with 收 (so 不收, 撤…, 候选 and blank do not).
func Included(accepted string) bool { return strings.HasPrefix(accepted, "收") }

func parse(line string) (row, error) {
	c := strings.Split(line, "\t")
	if len(c) != 16 {
		return row{}, fmt.Errorf("列数 %d，须为 16", len(c))
	}
	id := Key{c[0], c[1]}
	r := row{id: id, raw: line, fields: c, from: normalize(c[2]), to: normalize(c[3]),
		included: Included(c[14]), pending: c[10] == "候选" || trim(c[12]) == "",
		analogy: relation(id, c[5]) == relationAnalogy}
	if trim(c[1]) == "" {
		return r, fmt.Errorf("空 key")
	}
	if r.included && (r.from == "" || r.to == "") {
		return r, fmt.Errorf("空端点")
	}
	return r, nil
}

// Load preserves all 16 original fields for check. The projection is strictly
// the header plus included rows in source order, including their final LF.
func Load(raw []byte) (*Table, error) {
	if !utf8.Valid(raw) || bytes.ContainsRune(raw, '\r') || !bytes.HasSuffix(raw, []byte("\n")) {
		return nil, fmt.Errorf("要求 UTF-8、LF 分行和末尾 LF")
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	if lines[0] != Header {
		return nil, fmt.Errorf("表头不匹配")
	}
	t := &Table{srcSHA: digest(raw), root: -1, rows: make([]row, 0, len(lines)-1)}
	seen := make(map[Key]bool, len(lines))
	ids := map[string]int{}
	intern := func(label string) int {
		if n, ok := ids[label]; ok {
			return n
		}
		n := len(ids)
		ids[label] = n
		t.labels = append(t.labels, label)
		return n
	}
	h := sha256.New()
	h.Write([]byte(Header + "\n"))
	for i, line := range lines[1:] {
		r, err := parse(line)
		if err != nil {
			return nil, fmt.Errorf("行 %d: %w", i+2, err)
		}
		if seen[r.id] {
			return nil, fmt.Errorf("行 %d: 重复键 %v", i+2, r.id)
		}
		seen[r.id] = true
		if r.included {
			h.Write([]byte(line))
			h.Write([]byte{'\n'})
			r.u, r.v = intern(r.from), intern(r.to)
			if r.id == root {
				t.root = r.u
			}
		}
		t.rows = append(t.rows, r)
	}
	if t.root < 0 {
		return nil, fmt.Errorf("缺收录根 Z0/Z0-1")
	}
	t.projectionSHA = hex.EncodeToString(h.Sum(nil))
	return t, nil
}
