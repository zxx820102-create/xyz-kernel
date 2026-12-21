package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

var (
	// 候选措辞：真冲突时说清发生了什么和怎么办。
	errDirConflict = errors.New("同一条记录在库里有两份，正文或时间对不上，这一步先停下了，库里的东西没有被改动。怎么办：先别删库；如果是刚导入的文件引起的，把它单独放进一个新文件夹再试，或到 GitHub 提个问题并附上这一行。 / Two copies of the same record disagree (text or time), so this step stopped and nothing in your vault was changed. What to do: do not delete the vault; if a file you just imported caused it, try that file alone in a new folder, or open a GitHub issue with this line.")
	errLoopback    = errors.New("studio only listens on loopback (127.0.0.1, localhost, or [::1])")
)

type vaultSearchItem struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Role   string `json:"role"`
	Text   string `json:"text"`
	Volume string `json:"volume"`
	// Set only by searchVaultContext (Studio and the search command); the
	// MCP search keeps its old shape. Text stays whole: Snippet is a view of it.
	Snippet []searchSpan `json:"snippet,omitempty"`
	Cut     bool         `json:"cut,omitempty"`
	Time    string       `json:"time,omitempty"`  // when the record was written if the export said so, else when its volume was sealed (UTC); empty = unknown
	Title   string       `json:"title,omitempty"` // conversation title from the export
	Conv    string       `json:"conv,omitempty"`  // conversation id from the export
	Self    bool         `json:"self,omitempty"`
}

type vaultSearchResult struct {
	Volumes  int               `json:"volumes"`
	Total    int               `json:"total"`
	BySource map[string]int    `json:"by_source"`
	Matches  []vaultSearchItem `json:"matches"`
	Matched  int               `json:"matched,omitempty"` // matches before the limit cut
	Undated  int               `json:"undated,omitempty"` // matches left out of a date window: volume has no time
}

func listVaultVolumes(dir string) ([]string, error) {
	fi, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !fi.IsDir() {
		return nil, errPrivate
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasPrefix(name, "vol-") && filepath.Ext(name) == ".xyze" {
			out = append(out, filepath.Join(dir, name))
		}
	}
	sort.Strings(out)
	return out, nil
}

func loadAllVolumeRecords(dir string, key [32]byte) (map[string]record, map[string]string, int, error) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return nil, nil, 0, err
	}
	byID := make(map[string]record, len(snap.byID))
	maps.Copy(byID, snap.byID)
	volOf := make(map[string]string, len(snap.volOf))
	maps.Copy(volOf, snap.volOf)
	return byID, volOf, snap.volCount, nil
}

func formatConflictFreeVolumeName(dir string, raw []byte, now time.Time) string {
	sum := sha256.Sum256(raw)
	prefix := fmt.Sprintf("vol-%s-%s", now.UTC().Format("20060102T150405Z"), hex.EncodeToString(sum[:4]))
	candidate := filepath.Join(dir, prefix+".xyze")
	if _, err := os.Lstat(candidate); os.IsNotExist(err) {
		return candidate
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%09d.xyze", prefix, now.UTC().UnixNano()%1_000_000_000))
}

func ingestRecordsToDir(dir string, key [32]byte, incoming []record, perVol int) (added, skipped, written int, err error) {
	st, err := ingestRecordsEx(dir, key, incoming, perVol)
	return st.Added, st.Skipped, st.Written, err
}

// ingestStats: Enriched counts records already in the vault that gained a time,
// title or conversation from this import. They are written again (append-only,
// the old volume is untouched) but are not new records.
type ingestStats struct{ Added, Skipped, Enriched, Written int }

func ingestRecordsEx(dir string, key [32]byte, incoming []record, perVol int) (st ingestStats, err error) {
	added, skipped, written := 0, 0, 0
	if perVol <= 0 || perVol > maxRecords {
		perVol = maxRecords
	}
	if err = core.MkdirPrivate(dir); err != nil {
		return st, errPublish
	}
	existing, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil {
		return st, err
	}
	var fresh []record
	enriched := map[string]bool{}
	for _, r := range incoming {
		if !r.valid() {
			return st, errFormat
		}
		if prev, exists := existing[r["id"]]; exists {
			merged, ok := mergeRecords(prev, r)
			if !ok {
				return st, errDirConflict
			}
			if len(merged) == len(prev) {
				skipped++
				continue
			}
			existing[r["id"]] = merged
			enriched[r["id"]] = true
			fresh = append(fresh, merged)
			continue
		}
		existing[r["id"]] = r
		fresh = append(fresh, r)
	}
	st.Skipped, st.Enriched = skipped, len(enriched)
	if len(fresh) == 0 {
		return st, nil
	}
	for start := 0; start < len(fresh); {
		end := start + perVol
		if end > len(fresh) {
			end = len(fresh)
		}
		raw, eErr := encodeRows(fresh[start:end])
		for eErr != nil && end-start > 1 {
			end = start + (end-start)/2
			raw, eErr = encodeRows(fresh[start:end])
		}
		if eErr != nil {
			return ingestStats{added, skipped, st.Enriched, written}, eErr
		}
		volPath := formatConflictFreeVolumeName(dir, raw, time.Now().UTC())
		if err = seal(volPath, key, raw); err != nil {
			return ingestStats{added, skipped, st.Enriched, written}, err
		}
		for _, r := range fresh[start:end] {
			if !enriched[r["id"]] {
				added++
			}
		}
		written++
		start = end
	}
	return ingestStats{added, skipped, st.Enriched, written}, nil
}

func vaultStatsDir(dir string, key [32]byte) (vaultSearchResult, error) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return vaultSearchResult{}, err
	}
	bySource := make(map[string]int, len(snap.bySource))
	maps.Copy(bySource, snap.bySource)
	return vaultSearchResult{
		Volumes:  snap.volCount,
		Total:    len(snap.byID),
		BySource: bySource,
		Matches:  []vaultSearchItem{},
	}, nil
}

func searchVaultDir(dir string, key [32]byte, query, sourceFilter string, limit int) (vaultSearchResult, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return vaultSearchResult{}, err
	}
	bySource := make(map[string]int, len(snap.bySource))
	maps.Copy(bySource, snap.bySource)
	res := vaultSearchResult{
		Volumes:  snap.volCount,
		Total:    len(snap.byID),
		BySource: bySource,
		Matches:  []vaultSearchItem{},
	}
	q := strings.ToLower(strings.TrimSpace(query))
	sf := strings.TrimSpace(sourceFilter)
	qToks := tokenizeLocal(q)
	expQ := expandConceptTokens(qToks)

	ids := make([]string, 0, len(snap.byID))
	for id := range snap.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	type scoredItem struct {
		item  vaultSearchItem
		score float64
	}
	var scored []scoredItem
	for _, id := range ids {
		r := snap.byID[id]
		if sf != "" && r["source"] != sf {
			continue
		}
		sc := scoreBM25Record(q, qToks, expQ, id, r["text"], snap)
		if sc <= 0 {
			continue
		}
		scored = append(scored, scoredItem{
			item:  vaultSearchItem{ID: id, Source: r["source"], Role: r["role"], Text: r["text"], Volume: snap.volOf[id]},
			score: sc,
		})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		return snap.hitBefore(scored[i].score, scored[i].item.ID, scored[j].score, scored[j].item.ID)
	})
	if len(scored) > limit {
		scored = scored[:limit]
	}
	for _, s := range scored {
		res.Matches = append(res.Matches, s.item)
	}
	return res, nil
}

func buildHandoffExcerpt(dir string, key [32]byte, ids []string) (string, error) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# XYZ 安全交接摘录（仅含本人勾选条目，原件仍加密留存本机）\n\n")
	count := 0
	for _, id := range ids {
		r, ok := snap.byID[id]
		if !ok {
			continue
		}
		count++
		fmt.Fprintf(&b, "- [%s | %s | id:%s] %s\n", r["source"], r["role"], id[:12], strings.ReplaceAll(r["text"], "\n", " "))
	}
	if count == 0 {
		return "", errUnknown
	}
	return b.String(), nil
}

func makeRecord(source, srcSHA, pos, role, text string) record {
	idPayload, _ := json.Marshal([]string{schema, source, pos, role, text})
	sum := sha256.Sum256(idPayload)
	return record{
		"id":            hex.EncodeToString(sum[:]),
		"source":        source,
		"source_sha256": srcSHA,
		"role":          role,
		"text":          text,
		"visibility":    "private",
	}
}

func parseDirectInput(source, filename string, raw []byte) ([]record, error) {
	if isZip(raw) {
		return parseExportZip(source, bytes.NewReader(raw), int64(len(raw)))
	}
	if looksNonText(raw) {
		return nil, errNotText
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errFormat
	}
	if bytes.HasPrefix(trimmed, []byte(`{"schema":"`+schema+`"`)) {
		return decode(trimmed)
	}
	if !platform.MatchString(source) {
		source = "text"
	}
	sum := sha256.Sum256(raw)
	srcSHA := hex.EncodeToString(sum[:])

	if strings.HasSuffix(strings.ToLower(filename), ".json") || trimmed[0] == '[' || trimmed[0] == '{' {
		if parsed, ok := tryParsePlatformExportJSON(source, srcSHA, trimmed); ok {
			return parsed, nil
		}
	}

	if strings.HasSuffix(strings.ToLower(filename), ".jsonl") {
		var rows []record
		sc := bufio.NewScanner(bytes.NewReader(raw))
		sc.Buffer(make([]byte, 64<<10), 4<<20)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			var obj map[string]any
			if json.Unmarshal(line, &obj) != nil {
				continue
			}
			role, _ := obj["role"].(string)
			text, _ := obj["text"].(string)
			if text == "" {
				text, _ = obj["content"].(string)
			}
			if role != "user" && role != "assistant" {
				role = "note"
			}
			if strings.TrimSpace(text) != "" && len(text) <= maxText {
				rows = append(rows, makeRecord(source, srcSHA, fmt.Sprintf("line:%d", lineNo), role, text))
			}
		}
		if len(rows) > 0 {
			return rows, nil
		}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" || len(text) > maxText {
		return nil, errFormat
	}
	return []record{makeRecord(source, srcSHA, "file:"+filename, "note", text)}, nil
}

// mergeRecords is the one conflict rule for two copies of the same id: the
// fixed fields must be equal, and an optional key present in both must agree.
// Two keys are not part of what the record says and never conflict; the first
// copy's value is kept: source_sha256 is where the copy came from (the id
// already covers source, position, role and text, so a newer export of the same
// chats keeps the first hash), and title is a name the user may have changed on
// the platform between two exports. The time must still agree.
// The result carries every key either copy has, so a later import of the same
// file can add a time to a record an older version stored without one.
func mergeRecords(a, b record) (record, bool) {
	out := make(record, len(a)+len(b))
	maps.Copy(out, a)
	for k, v := range b {
		if prev, ok := out[k]; ok {
			if prev != v && k != "source_sha256" && k != "title" {
				return nil, false
			}
			continue
		}
		out[k] = v
	}
	return out, true
}

func runImportDir(dir string, key [32]byte, stdin io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(stdin, maxJSON+1))
	if err != nil {
		return errFormat
	}
	rows, err := decode(raw)
	if err != nil || len(rows) == 0 {
		return errFormat
	}
	added, skipped, written, err := ingestRecordsToDir(dir, key, rows, maxRecords)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "added=%d skipped=%d volumes_written=%d\n", added, skipped, written)
	return err
}

func runStatsDir(dir string, key [32]byte, out io.Writer) error {
	res, err := vaultStatsDir(dir, key)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "volumes=%d records=%d\n", res.Volumes, res.Total)
	return err
}
