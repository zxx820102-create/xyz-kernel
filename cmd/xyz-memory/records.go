package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	schema     = "xyz.memory.v1"
	maxJSON    = 32 << 20
	maxText    = 512 << 10
	maxRecords = 20000
)

var (
	digest    = regexp.MustCompile("^[0-9a-f]{64}$")
	platform  = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$")
	errFormat = errors.New("invalid or oversized xyz.memory.v1 data")
)

type record map[string]string

// Optional keys, written only when the export really had them. Anything else is
// still refused. Older builds and scripts/memory/memory_import.py refuse a record
// that carries these keys (known limit, see CHANGELOG).
const (
	maxTitle     = 400 // bytes
	maxOptionals = 3
	timeLayout   = "2006-01-02T15:04:05Z"
)

var convRe = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$")

// validTime: UTC to the second, after the Unix epoch and before 2^32 seconds.
func validTime(s string) bool {
	t, err := time.Parse(timeLayout, s)
	return err == nil && t.Unix() > 0 && t.Unix() < 1<<32
}

// optionalOK reports whether every key beyond the six fixed ones is a known
// optional key with a well-formed value.
func (r record) optionalOK() bool {
	for k, v := range r {
		switch k {
		case "id", "source", "source_sha256", "role", "text", "visibility":
		case "time":
			if !validTime(v) {
				return false
			}
		case "title":
			if len(v) > maxTitle || !utf8.ValidString(v) {
				return false
			}
		case "conv":
			if !convRe.MatchString(v) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (r record) valid() bool {
	role, text := r["role"], r["text"]
	return len(r) >= 6 && len(r) <= 6+maxOptionals && r.optionalOK() && digest.MatchString(r["id"]) && platform.MatchString(r["source"]) &&
		digest.MatchString(r["source_sha256"]) && r["visibility"] == "private" &&
		(role == "user" || role == "assistant" || role == "note") &&
		len(text) <= maxText && strings.TrimSpace(text) != ""
}

// Token-level decoding rejects duplicate keys and case aliases. Never put
// decoder errors, source names or untrusted field values into diagnostics.
func tokenIs(d *json.Decoder, want any) bool {
	v, err := d.Token()
	return err == nil && v == want
}

func decodeRecord(d *json.Decoder) (record, error) {
	if !tokenIs(d, json.Delim('{')) {
		return nil, errFormat
	}
	r := record{}
	for d.More() {
		k, e1 := d.Token()
		v, e2 := d.Token()
		key, ok1 := k.(string)
		value, ok2 := v.(string)
		_, dup := r[key]
		if e1 != nil || e2 != nil || !ok1 || !ok2 || dup || len(r) >= 6+maxOptionals {
			return nil, errFormat
		}
		r[key] = value
	}
	if !tokenIs(d, json.Delim('}')) || !r.valid() {
		return nil, errFormat
	}
	return r, nil
}

func decodeArray(d *json.Decoder) ([]record, error) {
	if !tokenIs(d, json.Delim('[')) {
		return nil, errFormat
	}
	rows := []record{}
	seen := map[string]bool{}
	for d.More() {
		if len(rows) >= maxRecords {
			return nil, errFormat
		}
		r, err := decodeRecord(d)
		if err != nil || seen[r["id"]] {
			return nil, errFormat
		}
		seen[r["id"]] = true
		rows = append(rows, r)
	}
	if !tokenIs(d, json.Delim(']')) {
		return nil, errFormat
	}
	return rows, nil
}

func decode(raw []byte) ([]record, error) {
	if len(raw) > maxJSON || !utf8.Valid(raw) {
		return nil, errFormat
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if !tokenIs(d, json.Delim('{')) {
		return nil, errFormat
	}
	var rows []record
	var version bool
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, errFormat
		}
		switch k {
		case "schema":
			if version || !tokenIs(d, schema) {
				return nil, errFormat
			}
			version = true
		case "records":
			if rows != nil {
				return nil, errFormat
			}
			rows, err = decodeArray(d)
			if err != nil {
				return nil, errFormat
			}
		default:
			return nil, errFormat
		}
	}
	if !version || rows == nil || !tokenIs(d, json.Delim('}')) {
		return nil, errFormat
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errFormat
	}
	return rows, nil
}

// Bound growth even if JSON escaping expands a record on re-encoding.
func encodeRows(rows []record) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(`{"schema":"` + schema + `","records":[`)
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for i, r := range rows {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := enc.Encode(r); err != nil || buf.Len() > maxJSON-1 {
			return nil, errFormat
		}
		buf.Truncate(buf.Len() - 1)
	}
	buf.WriteString("]}")
	return buf.Bytes(), nil
}
