package main

import (
	"crypto/sha256"
	"encoding/hex"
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
	// MCP search looks up each entry's time itself (mcpWhen). Text stays whole: Snippet is a view of it.
	Snippet []searchSpan `json:"snippet,omitempty"`
	Cut     bool         `json:"cut,omitempty"`
	Time    string       `json:"time,omitempty"`  // when the record was written if the export said so, else when its volume was sealed (UTC); empty = unknown
	Title   string       `json:"title,omitempty"` // conversation title from the export
	Conv    string       `json:"conv,omitempty"`  // conversation id from the export
	Self    bool         `json:"self,omitempty"`
	// Later is the entry that counts now, when the person has replaced this one;
	// Replaces are the short IDs this entry replaces (updates.go).
	Later     string   `json:"later,omitempty"`
	LaterText string   `json:"later_text,omitempty"`
	Replaces  []string `json:"replaces,omitempty"`
}

type vaultSearchResult struct {
	Volumes  int               `json:"volumes"`
	Total    int               `json:"total"`
	BySource map[string]int    `json:"by_source"`
	Matches  []vaultSearchItem `json:"matches"`
	Matched  int               `json:"matched,omitempty"`  // matches before the limit cut
	Undated  int               `json:"undated,omitempty"`  // matches left out of a date window: volume has no time
	Repeated int               `json:"repeated,omitempty"` // entries that repeat a shown one, see twins.go
	// Old volumes holding forgotten records (never shown), and whether the
	// receipt could not be read, which skips the check.
	Hidden             []hiddenVol `json:"hidden_volumes,omitempty"`
	ReceiptsUnreadable bool        `json:"receipts_unreadable,omitempty"`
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

// ingestResult: Blocked counts records skipped because they were forgotten
// (they are also in Skipped); Resaved lists forgotten IDs the owner saved again
// by hand. Enriched counts records already in the vault that gained a time,
// title or conversation from this import: they are written again (append-only,
// the old volume is untouched) but are not new records, so not in Added.
type ingestResult struct {
	Added, Skipped, Enriched, Written, Blocked int
	Unsure                                     int // see recogniser.unsure
	Resaved                                    []string
}

// errRetract: the sentence was forgotten, saving it again needs its receipt row
// taken back, and that failed. Nothing was written.
var errRetract = errors.New("这句之前忘掉过，想记回需要先撤掉它的删除回执，但这一步没成，所以什么都没记下，库里也没有改动。请再运行一次；还不行，请查看库目录里的 forget-receipts.xyze 和 .xyz-forget。 / This sentence was forgotten before. Saving it again needs its deletion receipt row taken back, which failed, so nothing was saved and nothing changed. Run it again; if it still fails, check forget-receipts.xyze and .xyz-forget in the vault folder.")

// ingestRecords is the one way records enter a vault (import-dir, import-folder,
// Studio file drop and note box, remember). A forgotten ID is skipped unless
// byHand: the owner typing the sentence again is a new, explicit choice, so it
// is saved and its deletion receipt row is taken back first.
func ingestRecords(dir string, key [32]byte, incoming []record, perVol int, byHand bool, seats ...seatIndex) (res ingestResult, err error) {
	if perVol <= 0 || perVol > maxRecords {
		perVol = maxRecords
	}
	if err = core.MkdirPrivate(dir); err != nil {
		return res, errPublish
	}
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return res, err
	}
	fresh, enriched, err := planIngest(snap, incoming, byHand, &res, seats)
	if err != nil {
		return res, err
	}
	res.Enriched = len(enriched)
	// Retract before writing: if it fails nothing was saved and nothing changed.
	if len(res.Resaved) > 0 && retractForget(dir, key, res.Resaved) != nil {
		return ingestResult{}, errRetract
	}
	for start := 0; start < len(fresh); {
		end := min(start+perVol, len(fresh))
		raw, eErr := encodeRows(fresh[start:end])
		for eErr != nil && end-start > 1 {
			end = start + (end-start)/2
			raw, eErr = encodeRows(fresh[start:end])
		}
		if eErr != nil {
			return res, eErr
		}
		volPath := formatConflictFreeVolumeName(dir, raw, time.Now().UTC())
		if err = seal(volPath, key, raw); err != nil {
			return res, err
		}
		for _, r := range fresh[start:end] {
			if !enriched[r["id"]] {
				res.Added++
			}
		}
		res.Written++
		start = end
	}
	return res, nil
}

// planIngest decides which incoming records are new, which only add a time,
// title or conversation to a stored one (enriched; the merged record is what is
// written), and which are skipped. It fills the counters in res.
func planIngest(snap *vaultSnapshot, incoming []record, byHand bool, res *ingestResult, seats []seatIndex) ([]record, map[string]bool, error) {
	existing := maps.Clone(snap.byID)
	var fresh []record
	enriched := map[string]bool{}
	for _, r := range incoming {
		if !r.valid() {
			return nil, nil, errFormat
		}
	}
	known := recognise(snap, incoming, seats)
	res.Unsure = known.unsure
	for _, r := range incoming {
		if _, twin := snap.twinOf[r["id"]]; twin || known.have[r["id"]] {
			res.Skipped++
			continue
		}
		forgotten := known.forgot(r["id"])
		if known.gone[r["id"]] || (forgotten && !byHand) {
			res.Skipped++
			res.Blocked++
			continue
		}
		if forgotten {
			res.Resaved = append(res.Resaved, r["id"])
			// An old copy comes back the moment the receipt row goes: it is the
			// same sentence, so it is the one that stays. A second, different
			// record under one ID would lock the vault; copies that disagree
			// with each other would too, so nothing is done then.
			if olds := snap.hiddenRows[r["id"]]; len(olds) > 0 {
				acc := olds[0]
				for _, o := range olds[1:] {
					var ok bool
					if acc, ok = mergeRecords(acc, o); !ok {
						return nil, nil, errDirConflict
					}
				}
				res.Added++
				continue
			}
		}
		r = known.stored(r)
		if prev, exists := existing[r["id"]]; exists {
			merged, ok := mergeRecords(prev, r)
			if !ok {
				return nil, nil, errDirConflict
			}
			if len(merged) == len(prev) {
				res.Skipped++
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
	return fresh, enriched, nil
}

func vaultStatsDir(dir string, key [32]byte) (vaultSearchResult, error) {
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
	res.noteHidden(snap)
	return res, nil
}

// search ranks entries by query, best first, at most limit (50 when unset, 100 at most).
func (snap *vaultSnapshot) search(query, sourceFilter string, limit int) vaultSearchResult {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	bySource := make(map[string]int, len(snap.bySource))
	maps.Copy(bySource, snap.bySource)
	res := vaultSearchResult{
		Volumes:  snap.volCount,
		Total:    len(snap.byID),
		BySource: bySource,
		Matches:  []vaultSearchItem{},
	}
	res.noteHidden(snap)
	q := strings.ToLower(strings.TrimSpace(query))
	sf := strings.TrimSpace(sourceFilter)
	qToks, expQ := queryTokens(q)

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
	return res
}

func runImportDir(ref vaultRef, key [32]byte, stdin io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(stdin, maxJSON+1))
	if err != nil {
		return errFormat
	}
	rows, err := decode(raw)
	if err != nil || len(rows) == 0 {
		return errFormat
	}
	res, err := ingestRecords(ref.dir, key, rows, maxRecords, false)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(out, "added=%d skipped=%d volumes_written=%d\n", res.Added, res.Skipped, res.Written); err == nil {
		warn(res.blockedNotice(ref))
	}
	return err
}

func runStatsDir(ref vaultRef, key [32]byte, out io.Writer) error {
	res, err := vaultStatsDir(ref.dir, key)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(out, "volumes=%d records=%d\n", res.Volumes, res.Total); err == nil {
		warn(res.terminalNotice(ref))
	}
	return err
}
