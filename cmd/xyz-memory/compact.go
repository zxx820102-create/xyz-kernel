package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

type compactReport struct {
	Applied       bool     `json:"applied"`
	VolumesBefore int      `json:"volumes_before"`
	VolumesAfter  int      `json:"volumes_after"`
	RecordsBefore int      `json:"records_before"`
	RecordsAfter  int      `json:"records_after"`
	ArchiveDir    string   `json:"archive_dir,omitempty"`
	ArchivedFiles []string `json:"archived_files,omitempty"`
	NewVolumes    []string `json:"new_volumes,omitempty"`
	Note          string   `json:"note"`
}

type stagedCompactChunk struct {
	tmpPath   string
	finalPath string
	wantRows  int
}

func parseCompact(args []string) (options, error) {
	o := options{command: "compact"}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--apply":
			o.yes = true
		case "--key":
			if i+1 >= len(args) || args[i+1] == "" {
				return options{}, errUsage
			}
			i++
			o.key = args[i]
		case "--dir":
			if i+1 >= len(args) || args[i+1] == "" {
				return options{}, errUsage
			}
			i++
			o.dir = args[i]
		case "--archive-dir":
			if i+1 >= len(args) || args[i+1] == "" {
				return options{}, errUsage
			}
			i++
			o.out = args[i]
		default:
			return options{}, errUsage
		}
	}
	if (o.key == "") != (o.dir == "") {
		return options{}, errUsage
	}
	return o, nil
}

func countUnrecognizedXYZE(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".xyze") && name != "forget-receipts.xyze" && !strings.HasPrefix(name, "vol-") {
			n++
		}
	}
	return n
}

func verifySourceVolumes(vols []string, key [32]byte) (int, error) {
	rawCount := 0
	for _, v := range vols {
		raw, err := openMemory(v, key)
		if err != nil {
			return 0, fmt.Errorf("source volume %s failed verification; vault untouched: %w", filepath.Base(v), err)
		}
		rows, err := decode(raw)
		if err != nil {
			return 0, fmt.Errorf("source volume %s decode failed; vault untouched: %w", filepath.Base(v), err)
		}
		rawCount += len(rows)
	}
	return rawCount, nil
}

func sweepStaleCompactTemps(dir, archiveDir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var moved []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, ".compact-") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if err := core.MkdirPrivate(archiveDir); err != nil {
			return moved, err
		}
		dst := filepath.Join(archiveDir, fmt.Sprintf("stale-%d-%s", time.Now().UTC().UnixNano(), strings.TrimPrefix(name, ".")))
		if err := os.Rename(filepath.Join(dir, name), dst); err != nil {
			return moved, err
		}
		moved = append(moved, filepath.Base(dst))
	}
	return moved, nil
}

func stageCompactedChunks(dir string, key [32]byte, merged []record, perVol int) ([]stagedCompactChunk, error) {
	var staged []stagedCompactChunk
	cleanup := func() {
		for _, s := range staged {
			_ = os.Remove(s.tmpPath)
		}
	}
	now := time.Now().UTC()
	for i := 0; i < len(merged); i += perVol {
		chunkRows := merged[i:min(i+perVol, len(merged))]
		raw, err := encodeRows(chunkRows)
		if err != nil {
			cleanup()
			return nil, err
		}
		sum := sha256.Sum256(raw)
		tmpPath := filepath.Join(dir, fmt.Sprintf(".compact-%d-%d-%s.tmp", i, now.UnixNano(), hex.EncodeToString(sum[:4])))
		if err := seal(tmpPath, key, raw); err != nil {
			cleanup()
			return nil, err
		}
		vRaw, err := openMemory(tmpPath, key)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("staged volume failed post-write verify: %w", err)
		}
		vRows, err := decode(vRaw)
		if err != nil || len(vRows) != len(chunkRows) {
			cleanup()
			return nil, errors.New("staged volume record count mismatch; vault untouched")
		}
		finalPath := formatConflictFreeVolumeName(dir, raw, now.Add(time.Duration(i)*time.Millisecond))
		staged = append(staged, stagedCompactChunk{tmpPath: tmpPath, finalPath: finalPath, wantRows: len(chunkRows)})
	}
	return staged, nil
}

var compactRenameFn = os.Rename

func swapArchivedAndStaged(vols []string, archiveDir string, staged []stagedCompactChunk) ([]string, []string, error) {
	if err := core.MkdirPrivate(archiveDir); err != nil {
		return nil, nil, err
	}
	cleanupStaged := func() {
		for _, s := range staged {
			_ = os.Remove(s.tmpPath)
		}
	}
	// Publish ALL new compacted volumes FIRST so a SIGKILL mid-flight can never
	// leave the vault missing records (mergeRecords deduplicates overlap).
	var published, newNames []string
	rollbackPublished := func() {
		for _, p := range published {
			_ = os.Remove(p)
		}
		cleanupStaged()
	}
	for _, s := range staged {
		if err := compactRenameFn(s.tmpPath, s.finalPath); err != nil {
			rollbackPublished()
			return nil, nil, fmt.Errorf("publish compacted volume failed (rolled back): %w", err)
		}
		published = append(published, s.finalPath)
		newNames = append(newNames, filepath.Base(s.finalPath))
	}

	type movedPair struct{ src, dst string }
	var archived []movedPair
	var archivedNames []string
	for _, v := range vols {
		dst := filepath.Join(archiveDir, filepath.Base(v))
		if err := compactRenameFn(v, dst); err != nil {
			for i := len(archived) - 1; i >= 0; i-- {
				_ = os.Rename(archived[i].dst, archived[i].src)
			}
			rollbackPublished()
			return nil, nil, fmt.Errorf("archive move failed (rolled back): %w", err)
		}
		archived = append(archived, movedPair{src: v, dst: dst})
		archivedNames = append(archivedNames, filepath.Base(v))
	}
	return archivedNames, newNames, nil
}

func precheckArchiveTargets(vols []string, archiveDir string) error {
	for _, v := range vols {
		dst := filepath.Join(archiveDir, filepath.Base(v))
		if _, err := os.Stat(dst); err == nil {
			return fmt.Errorf("archive target already exists: %s; refusing to overwrite (vault untouched)", dst)
		}
	}
	return nil
}

func applyCompactPlan(dir string, key [32]byte, vols []string, merged []record, perVol int, archiveDir string, rep compactReport) (compactReport, error) {
	if archiveDir == "" {
		archiveDir = filepath.Join(filepath.Dir(filepath.Clean(dir)), "vault-archive-"+time.Now().UTC().Format("20060102T150405Z"))
	}
	rep.ArchiveDir = archiveDir
	if err := precheckArchiveTargets(vols, archiveDir); err != nil {
		return compactReport{}, err
	}
	staleMoved, err := sweepStaleCompactTemps(dir, archiveDir)
	if err != nil {
		return compactReport{}, fmt.Errorf("上次压缩中断留下的临时文件清理失败 / failed sweeping stale compact temp files: %w", err)
	}
	staged, err := stageCompactedChunks(dir, key, merged, perVol)
	if err != nil {
		return compactReport{}, err
	}
	archivedNames, newNames, err := swapArchivedAndStaged(vols, archiveDir, staged)
	if err != nil {
		return compactReport{}, err
	}
	defaultVaultCache.invalidate(dir, key)
	rep.ArchivedFiles = archivedNames
	rep.NewVolumes = newNames
	staleNote := ""
	if len(staleMoved) > 0 {
		staleNote = fmt.Sprintf(" 上次压缩中断留下的 %d 个临时文件已挪到 %s，库里记录没少。 / Moved %d stale temp file(s) from an interrupted compact into %s; no records lost.", len(staleMoved), archiveDir, len(staleMoved), archiveDir)
	}
	rep.Note = fmt.Sprintf("compacted cleanly; originals archived in %s (note: future forget does not modify archived copies; move archived vol-*.xyze back to restore).%s", archiveDir, staleNote)
	return rep, nil
}

func compactVaultDir(dir string, key [32]byte, archiveDir string, apply bool, perVol int) (compactReport, error) {
	if perVol <= 0 || perVol > maxRecords {
		perVol = maxRecords
	}
	lock, err := lockForget(dir)
	if err != nil {
		return compactReport{}, err
	}
	defer lock.Close()

	vols, err := listVaultVolumes(dir)
	if err != nil {
		return compactReport{}, err
	}
	if len(vols) == 0 {
		if bad := countUnrecognizedXYZE(dir); bad > 0 {
			return compactReport{}, fmt.Errorf("found %d non-standard .xyze file(s) in %s and 0 vol-*.xyze volumes; refusing to report compact", bad, dir)
		}
		return compactReport{Note: "already compact (0 volumes)"}, nil
	}
	rawCount, err := verifySourceVolumes(vols, key)
	if err != nil {
		return compactReport{}, err
	}
	defaultVaultCache.invalidate(dir, key)
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return compactReport{}, fmt.Errorf("snapshot failed; vault untouched: %w", err)
	}
	if len(vols) < 2 {
		return compactReport{
			VolumesBefore: len(vols), VolumesAfter: len(vols),
			RecordsBefore: rawCount, RecordsAfter: len(snap.byID),
			Note: "already compact (fewer than 2 volumes)",
		}, nil
	}

	ids := make([]string, 0, len(snap.byID))
	for id := range snap.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	merged := make([]record, 0, len(ids))
	for _, id := range ids {
		merged = append(merged, snap.withSavedTime(id))
	}
	chunks := (len(merged) + perVol - 1) / perVol
	rep := compactReport{
		Applied: apply, VolumesBefore: len(vols), VolumesAfter: chunks,
		RecordsBefore: rawCount, RecordsAfter: len(merged), ArchiveDir: archiveDir,
		Note: "dry-run only; pass --apply to compact and archive original volumes (originals are never deleted)",
	}
	if !apply {
		return rep, nil
	}
	return applyCompactPlan(dir, key, vols, merged, perVol, archiveDir, rep)
}

func runCompactWithKey(o options, key [32]byte, out io.Writer) error {
	rep, err := compactVaultDir(o.dir, key, o.out, o.yes, maxRecords)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}
