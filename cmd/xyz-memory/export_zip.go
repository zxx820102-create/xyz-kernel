package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Limits for opening an export zip. Nothing is trusted from the zip header: the
// bytes of each conversations file are counted as they are read.
const (
	maxExportJSON     = 128 << 20 // one conversations*.json after unzipping (RAM is about ten times this while parsing)
	maxZipTotal       = 1 << 30   // all conversations files together
	maxZipEntries int = 1e5       // entries in the zip (real exports hold thousands of images)
)

// 候选措辞：下面这些给用户看的报错都待项目负责人定。
var (
	convFileRe   = regexp.MustCompile("(?i)^conversations(-[0-9]+)?\\.json$")
	errZipBad    = errors.New("这个 zip 打不开，可能没下载完整。原文件没有动，先没有存。 / This zip cannot be opened; it may be incomplete. Your original is untouched and nothing was saved.")
	errZipNoConv = errors.New("这个 zip 里没找到 conversations.json（ChatGPT 的官方导出里有）。请确认拖进来的是 ChatGPT「导出数据」发来的那个 zip；先没有存。 / No conversations.json in this zip (ChatGPT's official export has one). Nothing was saved.")
	errZipRead   = errors.New("zip 里的 conversations.json 读不懂，先没有存。 / conversations.json in this zip could not be read. Nothing was saved.")
	errZipMany   = fmt.Errorf("这个 zip 里的文件超过 %d 个，不像 ChatGPT 的导出，先没有存。 / This zip holds more than %d entries, which does not look like an export; nothing was saved.", maxZipEntries, maxZipEntries)
	errZipBig    = fmt.Errorf("zip 里的 conversations.json 解压后超过 %d MB，现在一次读不了，先没有存（原文件没动）。怎么办：目前还没有更大的读法，欢迎到 GitHub 提个问题告诉我们这个大小。 / conversations.json is over %d MB unzipped and cannot be read in one go yet. Nothing was saved; your original is untouched.", maxExportJSON>>20, maxExportJSON>>20)
)

func isZip(raw []byte) bool { return bytes.HasPrefix(raw, []byte("PK\x03\x04")) }

// readExportZip returns the conversations*.json files inside an export zip, in
// name order, and nothing else: images, chat.html and user.json are never read.
func readExportZip(ra io.ReaderAt, size int64) ([][]byte, error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return nil, errZipBad
	}
	if len(zr.File) > maxZipEntries {
		return nil, errZipMany
	}
	var picked []*zip.File
	for _, f := range zr.File {
		base := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		if !f.FileInfo().IsDir() && convFileRe.MatchString(base) {
			picked = append(picked, f)
		}
	}
	sort.Slice(picked, func(i, j int) bool { return picked[i].Name < picked[j].Name })
	var parts [][]byte
	total := 0
	for _, f := range picked {
		rc, err := f.Open()
		if err != nil {
			return nil, errZipBad
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxExportJSON+1))
		rc.Close()
		if err != nil {
			return nil, errZipBad
		}
		if total += len(data); len(data) > maxExportJSON || total > maxZipTotal {
			return nil, errZipBig
		}
		parts = append(parts, data)
	}
	if len(parts) == 0 {
		return nil, errZipNoConv
	}
	return parts, nil
}

// parseExportZip reads the conversations in an export zip. The source hash is
// taken over each unzipped file, so the same conversations.json imported on its
// own and inside a zip gives the same records.
func parseExportZip(source string, ra io.ReaderAt, size int64, seats ...seatIndex) ([]record, error) {
	parts, err := readExportZip(ra, size)
	if err != nil {
		return nil, err
	}
	if !platform.MatchString(source) {
		source = "text"
	}
	var rows []record
	for _, p := range parts {
		sum := sha256.Sum256(p)
		got, ok := tryParsePlatformExportJSON(source, hex.EncodeToString(sum[:]), bytes.TrimSpace(p), seats...)
		if !ok {
			return nil, errZipRead
		}
		rows = append(rows, got...)
	}
	return rows, nil
}

func parseExportZipFile(source, p string, size int64, seats ...seatIndex) ([]record, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, errZipBad
	}
	defer f.Close()
	return parseExportZip(source, f, size, seats...)
}

// tooBigMessage is shown when a request is over the Studio limit. It names the
// limit and a command that has no such limit. (候选措辞)
func tooBigMessage(vaultDir string) string {
	// The program is rarely on PATH (installer: ~/.local/bin; download: ./xyz-memory-…;
	// source: ./bin), so the command names the running file, like the MCP config does.
	prog := "~/.local/bin/xyz-memory"
	if exe, err := resolvedExecutable(os.Executable)(); err == nil && filepath.IsAbs(exe) {
		prog = shellQuote(exe)
	}
	zipLimitMB := maxStudioImport * 74 / 100 >> 20 // same figure as the page: base64 grows a file by a third
	base := filepath.Dir(vaultDir)
	cmd := fmt.Sprintf("%s import-folder --key %s --dir %s --from ~/Downloads/xyz-import", prog, shellQuote(filepath.Join(base, "owner.key")), shellQuote(vaultDir))
	return fmt.Sprintf("这个文件太大：Studio 一次最多收 %d MB（zip 约 %d MB），先没有存，原文件没动。怎么办：把它放进文件夹 ~/Downloads/xyz-import（没有就新建；用别的文件夹就改掉命令里的路径），在终端运行\n%s\nzip 可以直接放进去，不受这个限制（解压后的 conversations.json 仍以 %d MB 为限）。\n"+
		"This file is over the %d MB Studio takes at once (about %d MB for a zip). Nothing was saved. Put it in a folder and run the command above; a zip can go in as is.",
		maxStudioImport>>20, zipLimitMB, cmd, maxExportJSON>>20, maxStudioImport>>20, zipLimitMB)
}
