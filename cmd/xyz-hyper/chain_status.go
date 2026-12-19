package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const cosmosGolden = "kernel/chain/testdata/frozen.golden"

// Renderers see only aggregate counts and a version stamp. Keep the full
// digest, private sub-counts and source records out of this projection.
type cosmosStatus struct {
	Reachable int          `json:"reachable"`
	Total     int          `json:"total"`
	Percent   string       `json:"percent"`
	Weak      int          `json:"weak_components"`
	SHA12     string       `json:"sha12"`
	Human     *cosmosHuman `json:"human"`
	AsOf      time.Time    `json:"as_of"`
}

type cosmosHuman struct {
	A     int `json:"a"`
	B     int `json:"b"`
	Total int `json:"total"`
}

func firstCosmosRow(raw []byte) (string, []json.RawMessage, error) {
	bad := errors.New("frozen.golden 需要以完整源摘要为键的首条基准")
	// The first member is current. A map (even a sorted one) loses that order.
	if !json.Valid(raw) {
		return "", nil, bad
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, _ := d.Token(); tok != json.Delim('{') || !d.More() {
		return "", nil, bad
	}
	tok, _ := d.Token()
	key, _ := tok.(string)
	digest, err := hex.DecodeString(key)
	if err != nil || len(digest) != sha256.Size || key != strings.ToLower(key) {
		return "", nil, bad
	}
	var row []json.RawMessage
	if err := d.Decode(&row); err != nil || len(row) != 6 {
		return "", nil, bad
	}
	return key, row, nil
}

func (s *cosmosStatus) decodeGolden(key string, row []json.RawMessage) error {
	bad := errors.New("首条基准的读数、百分比或短摘要不符")
	// Skip the private sub-counts at index 4.
	for i, dst := range []any{&s.Reachable, &s.Total, &s.Percent, &s.Weak, nil, &s.SHA12} {
		if dst != nil && (string(row[i]) == "null" || json.Unmarshal(row[i], dst) != nil) {
			return bad
		}
	}
	if s.Reachable < 0 || s.Total <= 0 || s.Reachable > s.Total || s.Weak < 1 || s.Weak > s.Total {
		return bad
	}
	if s.SHA12 != key[:12] || s.Percent != fmt.Sprintf("%.1f%%", 100*float64(s.Reachable)/float64(s.Total)) {
		return bad
	}
	return nil
}

func humanCounts(path, key string, total int) (*cosmosHuman, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r struct {
		SrcSHA    string
		Canonical struct {
			Mode                            string
			HumanSteps, Reached, ViaPending *int
		}
	}
	if json.Unmarshal(raw, &r) != nil || r.SrcSHA != key || r.Canonical.Mode != "B" {
		return nil, errors.New("需要与首条基准同源的 human-reach JSON（完整摘要、Canonical B）")
	}
	c := r.Canonical
	if c.HumanSteps == nil || c.Reached == nil || c.ViaPending == nil {
		return nil, errors.New("人步读数缺项")
	}
	n, b, pending := *c.HumanSteps, *c.Reached, *c.ViaPending
	if n <= 0 || n > total || b > n || pending < 0 || pending > b {
		return nil, errors.New("人步读数范围错误")
	}
	return &cosmosHuman{A: b - pending, B: b, Total: n}, nil
}

func cosmosTime(at string) (time.Time, error) {
	if at == "" {
		raw, err := exec.Command("date", "-u", "+%Y-%m-%dT%H:%M:%SZ").Output()
		if err != nil {
			return time.Time{}, fmt.Errorf("date: %w (可用 --at 传入 date 的 RFC3339 结果)", err)
		}
		at = strings.TrimSpace(string(raw))
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, err
	}
	return t.In(time.FixedZone("UTC+8", 8*60*60)).Truncate(time.Second), nil
}

func runCosmosStatus(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("chain status", flag.ContinueOnError)
	fs.SetOutput(out)
	human := fs.String("human-reach", "", "同一冻结源的 human-reach JSON")
	portal := fs.String("portal", "", "可选的本地页面目录，需有 cosmos.html")
	at := fs.String("at", "", "重放 date 取得的 RFC3339 时点（默认现取）")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("chain status 不接收链表")
	}
	raw, err := os.ReadFile(cosmosGolden)
	if err != nil {
		return err
	}
	key, row, err := firstCosmosRow(raw)
	if err != nil {
		return err
	}
	var s cosmosStatus
	if err := s.decodeGolden(key, row); err != nil {
		return err
	}
	if s.Human, err = humanCounts(*human, key, s.Total); err != nil {
		return err
	}
	if s.AsOf, err = cosmosTime(*at); err != nil {
		return err
	}
	if err := s.writeStatus(*portal); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, s.summary(false))
	return err
}
