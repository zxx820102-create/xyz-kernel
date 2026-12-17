package chain

import (
	"bytes"
	"sort"
	"strings"
)

// quote writes the exact UTF-8 subset specified in ADR 0005. encoding/json
// would escape U+2028 and U+2029 even with HTML escaping disabled.
func quote(b *bytes.Buffer, s string) {
	const hex = "0123456789abcdef"
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 32 {
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&15])
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}

type evidence struct{ seg, key, side, scale, period string }

func array(b *bytes.Buffer, list []evidence, field string) {
	b.WriteByte('[')
	for i, e := range list {
		if i > 0 {
			b.WriteByte(',')
		}
		if field == "evidence" {
			b.WriteByte('[')
			quote(b, e.seg)
			b.WriteByte(',')
			quote(b, e.key)
			b.WriteByte(',')
			quote(b, e.side)
			b.WriteByte(']')
			continue
		}
		s := e.scale
		if field == "period" {
			s = e.period
		}
		if s == "" {
			b.WriteString("null")
		} else {
			quote(b, s)
		}
	}
	b.WriteByte(']')
}

func node(b *bytes.Buffer, id, label string, refs []evidence) {
	sort.Slice(refs, func(i, j int) bool {
		a, c := refs[i], refs[j]
		if a.seg != c.seg {
			return a.seg < c.seg
		}
		if a.key != c.key {
			return a.key < c.key
		}
		return a.side < c.side
	})
	b.WriteString(id + "\t" + label + "\t")
	for _, field := range []string{"scale", "period", "evidence"} {
		b.WriteByte('\t')
		array(b, refs, field)
	}
	b.WriteByte('\n')
}

// Tables builds both projections from one parse. No proposed parent links.
func (t *Table) Tables() (edges, nodes []byte) {
	ids := make([]string, len(t.labels))
	order := make([]int, len(ids))
	refs := make([][]evidence, len(ids))
	for i, label := range t.labels {
		ids[i] = digest([]byte(label))
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return ids[order[i]] < ids[order[j]] })
	var e, n bytes.Buffer
	e.WriteString(Header + "\tfrom_id\tto_id\n")
	n.WriteString("id\tlabel\tparent\tscale\tperiod\tevidence\n")
	for _, r := range t.rows {
		if !r.included {
			continue
		}
		e.WriteString(r.raw + "\t" + ids[r.u] + "\t" + ids[r.v] + "\n")
		for i, v := range [2]int{r.u, r.v} {
			side := "from"
			if i == 1 {
				side = "to"
			}
			refs[v] = append(refs[v], evidence{r.id.Seg, r.id.Key, side, r.fields[7], r.fields[6]})
		}
	}
	for _, v := range order {
		node(&n, ids[v], t.labels[v], refs[v])
	}
	return e.Bytes(), n.Bytes()
}

// endpoint stores fingerprints, not source text, for the incremental GATE
// checks. The exact, width-folded and normalized forms have different roles.
type endpoint struct{ Raw, Width, Normalized string }

func forms(s, normalized string) endpoint {
	return endpoint{digest([]byte(s)), digest([]byte(strings.Map(width, s))), digest([]byte(normalized))}
}
