package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

type suitcaseEntry struct {
	Name    string `json:"name"`
	SHA256  string `json:"sha256"`
	Records int    `json:"records,omitempty"`
}

type suitcaseManifest struct {
	Schema          string          `json:"schema"`
	CreatedUTC      string          `json:"created_utc"`
	KeyKeptSeparate bool            `json:"key_kept_separate"`
	Volumes         []suitcaseEntry `json:"volumes"`
	Receipts        []suitcaseEntry `json:"receipts,omitempty"`
	TotalRecords    int             `json:"total_records"`
}

type suitcaseBlob struct {
	zipName string
	raw     []byte
}

const maxSuitcaseEntry = 64 << 20

type suitcaseResult struct {
	Action          string `json:"action"`
	SuitcasePath    string `json:"suitcase_path"`
	VaultDir        string `json:"vault_dir"`
	Volumes         int    `json:"volumes"`
	Receipts        int    `json:"receipts"`
	TotalRecords    int    `json:"total_records"`
	KeyKeptSeparate bool   `json:"key_kept_separate"`
	NextStep        string `json:"next_step"`
}

func parseSuitcase(args []string) (options, error) {
	if len(args) == 0 || (args[0] != "pack" && args[0] != "restore") {
		return options{}, errUsage
	}
	o := options{command: "suitcase", source: args[0]}
	for i := 1; i < len(args); i++ {
		if i+1 >= len(args) || args[i+1] == "" {
			return options{}, errUsage
		}
		switch args[i] {
		case "--key":
			i++
			o.key = args[i]
		case "--dir":
			i++
			o.dir = args[i]
		case "--out":
			i++
			o.out = args[i]
		case "--in":
			i++
			o.in = args[i]
		default:
			return options{}, errUsage
		}
	}
	if o.key == "" || o.dir == "" {
		return options{}, errUsage
	}
	if o.source == "pack" && o.out == "" {
		return options{}, errUsage
	}
	if o.source == "restore" && o.in == "" {
		return options{}, errUsage
	}
	return o, nil
}

func containsKeyMaterial(data []byte, key [32]byte) bool {
	if bytes.Contains(data, key[:]) {
		return true
	}
	hexKey := []byte(hex.EncodeToString(key[:]))
	return bytes.Contains(bytes.ToLower(data), hexKey)
}

func isSafeSuitcaseMember(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) || strings.Contains(name, "..") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(name))
	if clean != name || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") {
		return false
	}
	return !strings.HasSuffix(strings.ToLower(name), ".key")
}

func packSuitcase(dir string, key [32]byte, outPath string) (suitcaseResult, error) {
	if _, err := os.Stat(outPath); err == nil {
		return suitcaseResult{}, fmt.Errorf("output suitcase already exists: %s (refusing to overwrite)", outPath)
	}
	vols, err := listVaultVolumes(dir)
	if err != nil {
		return suitcaseResult{}, err
	}
	if len(vols) == 0 {
		return suitcaseResult{}, errors.New("no vol-*.xyze volumes found to pack")
	}

	var manifest suitcaseManifest
	manifest.Schema = "xyz.suitcase.v1"
	manifest.CreatedUTC = time.Now().UTC().Format(time.RFC3339)
	manifest.KeyKeptSeparate = true

	var blobs []suitcaseBlob

	for _, v := range vols {
		plain, err := openMemory(v, key)
		if err != nil {
			return suitcaseResult{}, fmt.Errorf("volume %s failed verification; suitcase not created: %w", filepath.Base(v), err)
		}
		rows, err := decode(plain)
		if err != nil {
			return suitcaseResult{}, fmt.Errorf("volume %s decode failed; suitcase not created: %w", filepath.Base(v), err)
		}
		raw, err := os.ReadFile(v)
		if err != nil {
			return suitcaseResult{}, err
		}
		if containsKeyMaterial(raw, key) {
			return suitcaseResult{}, errors.New("refused: key material detected in volume payload")
		}
		sum := sha256.Sum256(raw)
		manifest.Volumes = append(manifest.Volumes, suitcaseEntry{
			Name: filepath.Base(v), SHA256: hex.EncodeToString(sum[:]), Records: len(rows),
		})
		manifest.TotalRecords += len(rows)
		blobs = append(blobs, suitcaseBlob{zipName: "vault/" + filepath.Base(v), raw: raw})
	}

	receiptPath := filepath.Join(dir, "forget-receipts.xyze")
	if raw, err := os.ReadFile(receiptPath); err == nil && len(raw) > 0 {
		if containsKeyMaterial(raw, key) {
			return suitcaseResult{}, errors.New("refused: key material detected in receipt")
		}
		sum := sha256.Sum256(raw)
		manifest.Receipts = append(manifest.Receipts, suitcaseEntry{
			Name: "forget-receipts.xyze", SHA256: hex.EncodeToString(sum[:]),
		})
		blobs = append(blobs, suitcaseBlob{zipName: "receipts/forget-receipts.xyze", raw: raw})
	}

	manBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return suitcaseResult{}, err
	}
	if err := writeSuitcaseZipAtomic(outPath, manBytes, blobs); err != nil {
		return suitcaseResult{}, err
	}
	return suitcaseResult{
		Action: "pack", SuitcasePath: outPath, VaultDir: dir,
		Volumes: len(manifest.Volumes), Receipts: len(manifest.Receipts),
		TotalRecords: manifest.TotalRecords, KeyKeptSeparate: true,
		NextStep: "钥匙未打入箱中：请用 key-split/key-recover 三张恢复卡或离线方式另行带去新电脑；还原后运行 xyz-memory studio --key FILE --dir DIR 打开。 / Key kept separate: transfer owner.key offline or via 2-of-3 key-split/key-recover; after restore run xyz-memory studio --key FILE --dir DIR.",
	}, nil
}

func writeSuitcaseZipAtomic(outPath string, manifestJSON []byte, blobs []suitcaseBlob) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	tmpPath := outPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmpPath)
	}
	zw := zip.NewWriter(f)
	mw, err := zw.Create("manifest.json")
	if err != nil {
		cleanup()
		return err
	}
	if _, err := mw.Write(manifestJSON); err != nil {
		cleanup()
		return err
	}
	for _, b := range blobs {
		w, err := zw.Create(b.zipName)
		if err != nil {
			cleanup()
			return err
		}
		if _, err := w.Write(b.raw); err != nil {
			cleanup()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func ensureEmptyDestDir(dstDir string) error {
	entries, err := os.ReadDir(dstDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("destination vault directory %s is not empty; refusing to overwrite", dstDir)
	}
	return nil
}

func readSuitcaseMembers(inPath string, key [32]byte) (suitcaseManifest, map[string][]byte, error) {
	zr, err := zip.OpenReader(inPath)
	if err != nil {
		return suitcaseManifest{}, nil, err
	}
	defer zr.Close()

	files := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		if !isSafeSuitcaseMember(f.Name) {
			return suitcaseManifest{}, nil, fmt.Errorf("unsafe or forbidden suitcase entry: %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return suitcaseManifest{}, nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxSuitcaseEntry+1))
		_ = rc.Close()
		if err != nil || int64(len(raw)) > maxSuitcaseEntry {
			return suitcaseManifest{}, nil, fmt.Errorf("failed reading entry %s", f.Name)
		}
		if containsKeyMaterial(raw, key) {
			return suitcaseManifest{}, nil, fmt.Errorf("forbidden key material found inside suitcase entry %s", f.Name)
		}
		files[f.Name] = raw
	}
	manRaw, ok := files["manifest.json"]
	if !ok {
		return suitcaseManifest{}, nil, errors.New("suitcase missing manifest.json")
	}
	var man suitcaseManifest
	if err := json.Unmarshal(manRaw, &man); err != nil || man.Schema != "xyz.suitcase.v1" || len(man.Volumes) == 0 {
		return suitcaseManifest{}, nil, errors.New("invalid suitcase manifest")
	}
	return man, files, nil
}

func stageSuitcaseFiles(man suitcaseManifest, files map[string][]byte, key [32]byte, stageDir string) ([]string, int, error) {
	var stagedNames []string
	totalRecs := 0
	for _, v := range man.Volumes {
		raw, ok := files["vault/"+v.Name]
		if !ok {
			return nil, 0, fmt.Errorf("missing volume %s in suitcase", v.Name)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != v.SHA256 {
			return nil, 0, fmt.Errorf("sha256 mismatch for volume %s", v.Name)
		}
		sp := filepath.Join(stageDir, v.Name)
		if err := writePrivateBytes(sp, raw); err != nil {
			return nil, 0, err
		}
		plain, err := openMemory(sp, key)
		if err != nil {
			return nil, 0, fmt.Errorf("volume %s failed decryption with provided key: %w", v.Name, err)
		}
		rows, err := decode(plain)
		if err != nil || len(rows) != v.Records {
			return nil, 0, fmt.Errorf("volume %s record count mismatch (got %d, manifest %d)", v.Name, len(rows), v.Records)
		}
		totalRecs += len(rows)
		stagedNames = append(stagedNames, v.Name)
	}
	if totalRecs != man.TotalRecords {
		return nil, 0, fmt.Errorf("total record count mismatch (got %d, manifest %d)", totalRecs, man.TotalRecords)
	}
	for _, rc := range man.Receipts {
		raw, ok := files["receipts/"+rc.Name]
		if !ok {
			return nil, 0, fmt.Errorf("missing receipt %s in suitcase", rc.Name)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != rc.SHA256 {
			return nil, 0, fmt.Errorf("sha256 mismatch for receipt %s", rc.Name)
		}
		if err := writePrivateBytes(filepath.Join(stageDir, rc.Name), raw); err != nil {
			return nil, 0, err
		}
		stagedNames = append(stagedNames, rc.Name)
	}
	return stagedNames, totalRecs, nil
}

func restoreSuitcase(inPath string, key [32]byte, dstDir string) (suitcaseResult, error) {
	if err := ensureEmptyDestDir(dstDir); err != nil {
		return suitcaseResult{}, err
	}
	man, files, err := readSuitcaseMembers(inPath, key)
	if err != nil {
		return suitcaseResult{}, err
	}
	parent := filepath.Dir(filepath.Clean(dstDir))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return suitcaseResult{}, err
	}
	stageDir, err := os.MkdirTemp(parent, ".suitcase-stage-*")
	if err != nil {
		return suitcaseResult{}, err
	}
	defer os.RemoveAll(stageDir)

	stagedNames, totalRecs, err := stageSuitcaseFiles(man, files, key, stageDir)
	if err != nil {
		return suitcaseResult{}, err
	}
	if err := core.MkdirPrivate(dstDir); err != nil {
		return suitcaseResult{}, err
	}
	for _, name := range stagedNames {
		if err := os.Rename(filepath.Join(stageDir, name), filepath.Join(dstDir, name)); err != nil {
			return suitcaseResult{}, err
		}
	}
	return suitcaseResult{
		Action: "restore", SuitcasePath: inPath, VaultDir: dstDir,
		Volumes: len(man.Volumes), Receipts: len(man.Receipts),
		TotalRecords: totalRecs, KeyKeptSeparate: true,
		NextStep: "已全部验签还原：运行 xyz-memory studio --key FILE --dir " + dstDir + " 打开；若包含遗忘回执可用 forget --verify-receipt 核对。 / Restored & verified: open with xyz-memory studio --key FILE --dir " + dstDir + ".",
	}, nil
}

func runSuitcaseWithKey(o options, key [32]byte, out io.Writer) error {
	var (
		res suitcaseResult
		err error
	)
	if o.source == "pack" {
		res, err = packSuitcase(o.dir, key, o.out)
	} else {
		res, err = restoreSuitcase(o.in, key, o.dir)
	}
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}
