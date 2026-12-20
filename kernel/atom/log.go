package atom

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

func (l *Log) Append(a Atom) error { return l.AppendBatchAs([]Atom{a}, "") }

// AppendAs appends an Atom using the caller-provided verified actor for supersede/consent authorization.
func (l *Log) AppendAs(a Atom, actor string) error { return l.AppendBatchAs([]Atom{a}, actor) }

type logState struct {
	byID       map[string]Atom
	superseded map[string]string
}

func (s logState) add(a Atom) {
	s.byID[a.ID] = a
	if a.Supersedes != "" {
		s.superseded[a.Supersedes] = a.ID
	}
}

func checkSupersede(st logState, a Atom, actor string) error {
	if a.Supersedes == a.ID {
		return fmt.Errorf("atom: cannot self-supersede %q", a.ID)
	}
	prev, ok := st.byID[a.Supersedes]
	if !ok {
		return fmt.Errorf("atom: supersedes unknown id %q", a.Supersedes)
	}
	if existing, forked := st.superseded[a.Supersedes]; forked {
		return fmt.Errorf("atom: %q already superseded by %q (single active version)", a.Supersedes, existing)
	}
	if !isPartyOf(prev, actor) {
		return fmt.Errorf("atom: only party may supersede %q (actor=%q)", prev.ID, actor)
	}
	if err := ValidateConsentChange(prev, a, actor); err != nil {
		return err
	}
	return checkNoCycle(st.byID, a.ID, a.Supersedes)
}

func checkNoCycle(byID map[string]Atom, newID, start string) error {
	seen := map[string]bool{newID: true}
	for cur := start; cur != ""; {
		if seen[cur] {
			return fmt.Errorf("atom: supersedes cycle detected at %q", cur)
		}
		seen[cur] = true
		p, exists := byID[cur]
		if !exists {
			break
		}
		cur = p.Supersedes
	}
	return nil
}

func encodeRecord(a Atom) ([]byte, error) {
	if a.ID == "" || a.ID != strings.TrimSpace(a.ID) {
		return nil, fmt.Errorf("atom: id %q must be non-empty without surrounding spaces", a.ID)
	}
	if err := a.Validate(); err != nil {
		return nil, fmt.Errorf("atom %q: %w", a.ID, err)
	}
	// No HTML escaping: json.Marshal would turn every <, > and & into 6 bytes and push a record that was
	// read fine past the line limit. Encode already ends the record with exactly one '\n'.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(a); err != nil {
		return nil, err
	}
	if buf.Len() > maxLogLineBytes {
		return nil, fmt.Errorf("atom %q: record is %d bytes, over the %d-byte line limit", a.ID, buf.Len(), maxLogLineBytes)
	}
	return buf.Bytes(), nil
}

// AppendBatchAs appends all atoms or none. Under an exclusive lock (cross-process where the OS supports it)
// it re-reads the log, checks every atom against the log plus the earlier atoms of the batch, writes the
// whole batch in one write (first terminating a cut-off last line), fsyncs, and reads back to confirm every
// atom landed. Any check failure writes nothing. A crash in the middle of the write can still leave a prefix
// of the batch on disk; there is no commit marker, so readers see those atoms as ordinary records.
func (l *Log) AppendBatchAs(batch []Atom, actor string) error {
	var buf []byte
	for _, a := range batch {
		line, err := encodeRecord(a)
		if err != nil {
			return err
		}
		buf = append(buf, line...)
	}
	if len(batch) == 0 {
		return nil
	}
	unlock, err := lockLog(l.path)
	if err != nil {
		return fmt.Errorf("atom: lock log: %w", err)
	}
	defer unlock()
	all, _, err := l.ReadAllWithStats()
	if err != nil {
		return err
	}
	st := logState{byID: make(map[string]Atom, len(all)+len(batch)), superseded: make(map[string]string, len(all))}
	for _, rec := range all {
		st.add(rec)
	}
	for _, a := range batch {
		if _, dup := st.byID[a.ID]; dup {
			return fmt.Errorf("atom: duplicate id %q", a.ID)
		}
		if a.Supersedes != "" {
			if err := checkSupersede(st, a, actor); err != nil {
				return err
			}
		}
		st.add(a)
	}
	if err := l.writeSynced(buf); err != nil {
		return err
	}
	return l.confirmLanded(batch)
}

func (l *Log) writeSynced(buf []byte) error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if size := info.Size(); size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			// A crash left a partial last line; end it so the new records start on their own line.
			buf = append([]byte{'\n'}, buf...)
		}
	}
	if n, err := f.Write(buf); err != nil || n != len(buf) {
		return fmt.Errorf("atom: short write %d/%d: %v", n, len(buf), err)
	}
	return f.Sync()
}

func (l *Log) confirmLanded(batch []Atom) error {
	all, _, err := l.ReadAllWithStats()
	if err != nil {
		return err
	}
	got := make(map[string]bool, len(all))
	for _, a := range all {
		got[a.ID] = true
	}
	for _, a := range batch {
		if !got[a.ID] {
			return fmt.Errorf("atom: %q not readable after write", a.ID)
		}
	}
	return nil
}
