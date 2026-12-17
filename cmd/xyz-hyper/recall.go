package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/chain"
)

const (
	sampleHeader  = "key\tfrom\tto\twhat"
	chainHeader   = "seg\t" + sampleHeader + "\thow\tmya\tscale\tpage\trevid\tgrade\t机械核\t非作者判\t判词理由\t收否\t原句"
	maxChainBytes = 8 << 20
	maxIndexBytes = 1 << 20
)

// Only these chain columns can reach the output. Never render a raw input row.
type chainHit struct {
	Key  string `json:"key"`
	From string `json:"from"`
	To   string `json:"to"`
	What string `json:"what"`
}

func cmdRecall(args []string) {
	if code := runRecall(args[2:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func validTerm(s string) bool {
	if len(s) > 512 || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

func runRecall(args []string, out, diagnostics io.Writer) int {
	if len(args) != 1 || !validTerm(args[0]) {
		fmt.Fprintln(diagnostics, "usage: xyz-hyper recall <term> (1-512 bytes, no controls)")
		return 2
	}
	path := os.Getenv("XYZ_CHAIN_TSV")
	if path == "" {
		path = "kernel/testdata/chain_sample.tsv"
	}
	rows, err := readChain(path)
	if err != nil {
		fmt.Fprintln(diagnostics, "recall: cannot read chain TSV (check XYZ_CHAIN_TSV, schema and size)")
		return 1
	}
	index := core.NewFastInvertedIndex(len(rows))
	for _, r := range rows {
		index.AddDoc(r.From + " " + r.To + " " + r.What)
	}
	ids := index.QueryO1(args[0])
	hits := make([]chainHit, 0, len(ids))
	for _, id := range ids {
		hits = append(hits, rows[id])
	}
	if err := json.NewEncoder(out).Encode(hits); err != nil {
		fmt.Fprintln(diagnostics, "recall: cannot write results")
		return 1
	}
	return 0
}

func readChain(path string) ([]chainHit, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxChainBytes {
		return nil, errors.New("invalid chain file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	limited := &io.LimitedReader{R: f, N: maxChainBytes + 1}
	rows, err := scanChain(limited)
	if limited.N == 0 {
		return nil, errors.New("chain grew beyond limit")
	}
	return rows, err
}

func scanChain(reader io.Reader) ([]chainHit, error) {
	sc := bufio.NewScanner(reader)
	if !sc.Scan() {
		return nil, errors.New("missing header")
	}
	offset := 0
	acceptedCol := -1 // the 4-column sample has no 收否 column: every row counts
	switch sc.Text() {
	case chainHeader:
		offset, acceptedCol = 1, 14
	case sampleHeader:
	default:
		return nil, errors.New("unexpected chain header")
	}
	width := strings.Count(sc.Text(), "\t") + 1
	var rows []chainHit
	budget := maxIndexBytes
	for sc.Scan() {
		fields := strings.SplitN(sc.Text(), "\t", width+1)
		if len(fields) != width || fields[offset] == "" || !utf8.Valid(sc.Bytes()) {
			return nil, errors.New("invalid chain row")
		}
		// Same 收录 judgement as chain.Load: 不收, 撤, 候选 and blank rows are never indexed.
		if acceptedCol >= 0 && !chain.Included(fields[acceptedCol]) {
			continue
		}
		v := fields[offset : offset+4]
		budget -= len(v[0]) + len(v[1]) + len(v[2]) + len(v[3]) + 2
		if budget < 0 || len(rows) >= 16384 {
			return nil, errors.New("chain index limit exceeded")
		}
		rows = append(rows, chainHit{v[0], v[1], v[2], v[3]})
	}
	return rows, sc.Err()
}
