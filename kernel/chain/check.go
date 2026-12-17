package chain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"unicode/utf8"
)

type leaf struct {
	Key
	SHA      string
	Included bool
	From, To endpoint
}

type Change struct {
	Key
	Kind   string `json:"kind"`
	Old    string `json:"old"`
	New    string `json:"new,omitempty"`
	Reason string `json:"reason"`
}

// An empty seg is legal but must be supplied. Reject duplicate JSON members
// instead of accepting the last value as the basis for a correction.
func (c *Change) UnmarshalJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return errors.New("更改依据须为对象")
	}
	fields := map[string]*string{"seg": &c.Seg, "key": &c.Key.Key, "kind": &c.Kind, "old": &c.Old, "new": &c.New, "reason": &c.Reason}
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return err
		}
		key, _ := name.(string)
		dst, ok := fields[key]
		if !ok {
			return fmt.Errorf("重复或未知更改字段 %q", key)
		}
		value, err := d.Token()
		if err != nil {
			return err
		}
		str, ok := value.(string)
		if !ok {
			return fmt.Errorf("更改字段 %q 须为字符串", key)
		}
		*dst = str
		delete(fields, key)
	}
	if c.Kind == "撤回" {
		if _, ok := fields["new"]; !ok {
			return errors.New("撤回不得列新摘要")
		}
		delete(fields, "new")
	}
	if len(fields) > 0 {
		return errors.New("更改依据缺字段")
	}
	return nil
}

// Manifest is an offline comparison baseline, not a registered release.
// The local index also fingerprints non-included rows for GATE checks.
type Manifest struct {
	Format, Algorithm, Source                 string
	Root                                      Key
	SrcSHA, ProjectionSHA, EdgesSHA, NodesSHA string
	EdgeCount, NodeCount                      int
	Previous                                  string
	Changes                                   []Change
	Leaves                                    []leaf
	IndexSHA                                  string
}

func (r row) leaf() leaf {
	return leaf{r.id, digest([]byte(r.raw + "\n")), r.included, forms(r.fields[2], r.from), forms(r.fields[3], r.to)}
}

func (t *Table) Manifest() Manifest {
	edges, nodes := t.Tables()
	m := Manifest{Format: "chain-comparison-v1", Algorithm: Algorithm, Root: root, Source: "COSMOS-TIME.tsv",
		SrcSHA: t.srcSHA, ProjectionSHA: t.projectionSHA, EdgesSHA: digest(edges), NodesSHA: digest(nodes),
		NodeCount: len(t.labels), Changes: []Change{}}
	for _, r := range t.rows {
		m.Leaves = append(m.Leaves, r.leaf())
		if r.included {
			m.EdgeCount++
		}
	}
	m.IndexSHA = m.checksum()
	return m
}
func (m Manifest) checksum() string {
	m.IndexSHA = ""
	raw, _ := json.Marshal(m)
	return digest(raw)
}

var sha = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (m Manifest) validate() error {
	if m.Format != "chain-comparison-v1" || m.Algorithm != Algorithm || m.Root != root || m.Source != "COSMOS-TIME.tsv" || m.checksum() != m.IndexSHA {
		return errors.New("上版清单格式、算法或校验和不符")
	}
	for _, s := range []string{m.SrcSHA, m.ProjectionSHA, m.NodesSHA, m.EdgesSHA} {
		if !sha.MatchString(s) {
			return errors.New("上版摘要无效")
		}
	}
	seen := map[Key]bool{}
	n := 0
	for _, l := range m.Leaves {
		if _, ok := seen[l.Key]; ok || trim(l.Key.Key) == "" || !sha.MatchString(l.SHA) {
			return errors.New("上版叶表键或摘要无效")
		}
		seen[l.Key] = l.Included
		if l.Included {
			n++
		}
	}
	if !seen[root] || n != m.EdgeCount || m.NodeCount < 1 {
		return errors.New("上版根或计数不符")
	}
	return nil
}

func decode(raw []byte, dst any) error {
	if !utf8.Valid(raw) {
		return errors.New("无效 UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if len(bytes.TrimSpace(raw[d.InputOffset():])) != 0 {
		return errors.New("多余 JSON")
	}
	return nil
}

func reconcile(prev, cur Manifest, changes []Change) error {
	expected := map[Key]Change{}
	now := map[Key]string{}
	for _, l := range cur.Leaves {
		if l.Included {
			now[l.Key] = l.SHA
		}
	}
	for _, l := range prev.Leaves {
		if !l.Included || now[l.Key] == l.SHA {
			continue
		}
		kind := "更正"
		if now[l.Key] == "" {
			kind = "撤回"
		}
		expected[l.Key] = Change{l.Key, kind, l.SHA, now[l.Key], ""}
	}
	for _, c := range changes {
		want, ok := expected[c.Key]
		want.Reason = c.Reason
		if !ok || trim(c.Reason) == "" || c != want {
			return fmt.Errorf("更改依据重复、多列、空白或不符 %v", c.Key)
		}
		delete(expected, c.Key)
	}
	for _, l := range prev.Leaves {
		if c, ok := expected[l.Key]; ok {
			return fmt.Errorf("缺 %s 依据 %s/%s（共 %d 条）", c.Kind, c.Seg, c.Key.Key, len(expected))
		}
	}
	return nil
}

type gate struct {
	adj    map[string][]string
	widths map[string]map[string]bool
	// mya of edges leaving (outs) and entering (ins) each normalized node, dated edges only.
	outs, ins map[string][]float64
	undated   *int
}

func (g gate) form(f endpoint) bool {
	known := g.widths[f.Width]
	conflict := known != nil && !known[f.Raw]
	if known == nil {
		known = map[string]bool{}
		g.widths[f.Width] = known
	}
	known[f.Raw] = true
	return conflict
}
func (g gate) reaches(start, end string) bool {
	seen := map[string]bool{start: true}
	q := []string{start}
	for i := 0; i < len(q); i++ {
		for _, v := range g.adj[q[i]] {
			if v == end {
				return true
			}
			if !seen[v] {
				seen[v] = true
				q = append(q, v)
			}
		}
	}
	return false
}

var mya = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?`)

// parseMya reads the leading number of the mya column. Anything else is undated.
func parseMya(age string) (float64, bool) {
	token := mya.FindString(trim(age))
	if token == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(token, 64)
	return v, err == nil
}

// backwards reports a step whose next edge is more than 50% older, and more
// than 1 Ma older, than the edge before it. Time must flow toward smaller mya.
func backwards(before, next float64) bool { return next > before*1.5 && next-before > 1 }

func (g gate) inspect(l leaf, age string, fresh bool) []error {
	var errs []error
	bad := func(kind string) { errs = append(errs, fmt.Errorf("%s %s/%s", kind, l.Seg, l.Key.Key)) }
	if fresh {
		if token := mya.FindString(trim(age)); token != "" {
			if v, err := strconv.ParseFloat(token, 64); err != nil || v > 1e5 {
				bad("mya 单位")
			}
		}
	}
	for _, f := range []endpoint{l.From, l.To} {
		if g.form(f) && fresh {
			bad("全半角")
		}
	}
	u, v := l.From.Normalized, l.To.Normalized
	if u == v {
		if fresh {
			bad("自环")
		}
	} else if l.Included {
		if fresh && g.reaches(v, u) {
			bad("新增环")
		}
		g.adj[u] = append(g.adj[u], v)
		if m, ok := parseMya(age); ok {
			if fresh {
				for _, o := range g.outs[v] {
					if backwards(m, o) {
						bad("时间倒流")
						break
					}
				}
				for _, i := range g.ins[u] {
					if backwards(i, m) {
						bad("时间倒流")
						break
					}
				}
			}
			g.outs[u] = append(g.outs[u], m)
			g.ins[v] = append(g.ins[v], m)
		} else if fresh && g.undated != nil {
			*g.undated++ // no year to compare: neither passed nor blocked
		}
	}
	return errs
}

func (t *Table) gates(prev, cur Manifest) (int, error) {
	undated := 0
	g := gate{map[string][]string{}, map[string]map[string]bool{}, map[string][]float64{}, map[string][]float64{}, &undated}
	old := map[Key]string{}
	at := map[Key]int{}
	for i, r := range t.rows {
		at[r.id] = i
	}
	for _, l := range prev.Leaves {
		old[l.Key] = l.SHA
		// An unchanged previous row still carries its year in the current table.
		age := ""
		if i, ok := at[l.Key]; ok && cur.Leaves[i].SHA == l.SHA {
			age = t.rows[i].fields[6]
		}
		g.inspect(l, age, false)
	}
	var errs []error
	for i, l := range cur.Leaves {
		if old[l.Key] != l.SHA {
			errs = append(errs, g.inspect(l, t.rows[i].fields[6], true)...)
		}
	}
	return undated, errors.Join(errs...)
}

// Check without a baseline is a full audit. A supplied empty file is an
// error, never a request to fall back to full audit.
// CheckDetail validates the table and returns the number of new edges whose mya cannot be read as
// a year: their time direction was not checked ("无年代，未核方向").
func (t *Table) CheckDetail(previous, changes []byte) (Manifest, int, error) {
	var prev Manifest
	m := t.Manifest()
	if previous != nil {
		if err := decode(previous, &prev); err != nil {
			return Manifest{}, 0, err
		}
		if err := prev.validate(); err != nil {
			return Manifest{}, 0, err
		}
		m.Previous = digest(previous)
	} else if changes != nil {
		return Manifest{}, 0, errors.New("更改依据须配 --prev")
	}
	if changes != nil {
		if err := decode(changes, &m.Changes); err != nil {
			return Manifest{}, 0, err
		}
		if m.Changes == nil {
			return Manifest{}, 0, errors.New("更改依据须为数组")
		}
	}
	if err := reconcile(prev, m, m.Changes); err != nil {
		return Manifest{}, 0, err
	}
	undated, err := t.gates(prev, m)
	if err != nil {
		return Manifest{}, undated, err
	}
	m.IndexSHA = m.checksum()
	return m, undated, nil
}
