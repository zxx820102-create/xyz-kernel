package atom

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

const maxLogLineBytes = 64 * 1024

// MaxLogLineBytes is the longest record line (newline included) a log reads or writes.
const MaxLogLineBytes = maxLogLineBytes

type ReadStats struct {
	SkippedOversize  int `json:"skipped_oversize"`
	SkippedTruncated int `json:"skipped_truncated"`
	SkippedCorrupt   int `json:"skipped_corrupt"`
}

// Total is the number of lines skipped for any reason.
func (s ReadStats) Total() int { return s.SkippedOversize + s.SkippedTruncated + s.SkippedCorrupt }

// Log is an append-only JSON Lines store for Atoms.
type Log struct{ path string }

func OpenLog(path string) *Log { return &Log{path: path} }

func (l *Log) ReadAll() ([]Atom, error) {
	out, _, err := l.ReadAllWithStats()
	return out, err
}

// ReadAllWithStats reads all valid JSONL Atom records, skipping lines >64KB, truncated trailing lines,
// and corrupt lines, and reports how many of each it skipped.
func (l *Log) ReadAllWithStats() ([]Atom, ReadStats, error) {
	var stats ReadStats
	f, err := os.Open(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, stats, nil
	}
	if err != nil {
		return nil, stats, err
	}
	defer f.Close()
	var out []Atom
	r := bufio.NewReaderSize(f, maxLogLineBytes)
	for {
		lineBytes, readErr := r.ReadBytes('\n')
		if len(lineBytes) > maxLogLineBytes {
			stats.SkippedOversize++
		} else if a, ok := parseLogLine(lineBytes, readErr == io.EOF, &stats); ok {
			out = append(out, a)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return out, stats, readErr
		}
	}
	return out, stats, nil
}

func parseLogLine(lineBytes []byte, atEOF bool, stats *ReadStats) (Atom, bool) {
	hasNewline := len(lineBytes) > 0 && lineBytes[len(lineBytes)-1] == '\n'
	line := strings.TrimSpace(string(lineBytes))
	if line == "" {
		return Atom{}, false
	}
	var a Atom
	if err := json.Unmarshal([]byte(line), &a); err != nil {
		if atEOF && !hasNewline {
			stats.SkippedTruncated++
		} else {
			stats.SkippedCorrupt++
		}
		return Atom{}, false
	}
	return a, true
}

func (l *Log) Current() ([]Atom, error) {
	all, err := l.ReadAll()
	if err != nil {
		return nil, err
	}
	replaced := map[string]bool{}
	seen := map[string]bool{}
	for _, a := range all {
		if a.Supersedes != "" && a.Supersedes != a.ID {
			replaced[a.Supersedes] = true
		}
	}
	var cur []Atom
	for _, a := range all {
		if replaced[a.ID] || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		cur = append(cur, a)
	}
	return cur, nil
}
