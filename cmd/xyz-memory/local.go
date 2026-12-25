package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxMatches = 30
	maxQuery   = 4096
)

var (
	errConflict = errors.New("same record ID has conflicting contents or provenance")
	errQuery    = errors.New("enter one non-empty search term of at most 4096 UTF-8 bytes")
)

// Both slices have already passed decode, including within-file ID uniqueness.
// Keep input order and require equality of all six fields, including provenance.
func combine(a, b []record) ([]record, error) {
	seen := make(map[string]record, len(a))
	for _, r := range a {
		seen[r["id"]] = r
	}
	merged := a[:len(a):len(a)]
	for _, r := range b {
		if prior, ok := seen[r["id"]]; ok {
			if !maps.Equal(prior, r) {
				return nil, errConflict
			}
			continue
		}
		if len(merged) >= maxRecords {
			return nil, errFormat
		}
		merged = append(merged, r)
	}
	return merged, nil
}

// onlyNew leaves out of b the sentences a already has, or that were forgotten,
// under another ID. A time, title or conversation only b knows is added to a's.
func onlyNew(a, b []record, forgotten *forgottenSet) ([]record, []record) {
	snap, at := &vaultSnapshot{byID: map[string]record{}, forgotten: forgotten}, map[string]int{}
	for i, r := range a {
		snap.byID[r["id"]], at[r["id"]] = r, i
		snap.order = append(snap.order, r["id"])
	}
	known, named := recognise(snap, b, snap.forgotten.asker(), nil), map[string]bool{}
	nameUpdates(named, a)
	nameUpdates(named, b)
	a = slices.Clone(a)
	b = slices.DeleteFunc(b, func(r record) bool {
		id, ok := known.as[r["id"]]
		if ok {
			a[at[id]], _ = mergeRecords(a[at[id]], known.stored(r))
		}
		_, dated := r.messageKey() // read as one with a's copy
		return (ok && !(dated && named[r["id"][:shortIDLen]])) || known.gone[r["id"]]
	})
	return a, b
}

func merge(o options, key [32]byte, a []record) ([]record, error) {
	raw, err := openMemory(o.with, key)
	if err != nil {
		return nil, err
	}
	b, err := decode(raw)
	if err != nil {
		return nil, err
	}
	b = dropForgotten(key, b, filepath.Dir(o.with), filepath.Dir(o.out))
	// dropForgotten has already said so if this receipt cannot be read.
	forgotten, _ := loadForgotten(filepath.Dir(o.out), key)
	rows, err := combine(onlyNew(a, b, forgotten))
	if err != nil {
		return nil, err
	}
	encoded, err := encodeRows(rows)
	if err != nil {
		return nil, err
	}
	return rows, seal(o.out, key, encoded)
}

// No command-line queries or persistent index. The terminal may echo input.
func query(in io.Reader) (string, error) {
	line, err := bufio.NewReaderSize(in, maxQuery+2).ReadSlice('\n')
	if err != nil || !utf8.Valid(line) {
		return "", errQuery
	}
	s := strings.TrimSuffix(string(line[:len(line)-1]), "\r")
	if len(s) > maxQuery || strings.TrimSpace(s) == "" {
		return "", errQuery
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return "", errQuery
		}
	}
	return strings.ToLower(strings.TrimSpace(s)), nil
}

func find(rows []record, in io.Reader, out io.Writer) error {
	if _, err := fmt.Fprintln(out, "Enter search term (visible on terminal)"); err != nil {
		return err
	}
	q, err := query(in)
	if err != nil {
		return err
	}
	total := 0
	for _, r := range rows {
		if !strings.Contains(strings.ToLower(r["text"]), q) {
			continue
		}
		total++
		if total <= maxMatches {
			if _, err := fmt.Fprintf(out, "%s %s %s\n", r["id"], r["role"], r["source"]); err != nil {
				return err
			}
		}
	}
	_, err = fmt.Fprintf(out, "total=%d shown=%d\n", total, min(total, maxMatches))
	return err
}
