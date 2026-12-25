package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	reEmail     = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reUnixHome  = regexp.MustCompile("/" + "Users" + `/[^/\s"']+|/` + "home" + `/[^/\s"']+|/` + "Volumes" + `/[^/\s"']+`)
	reWinHome   = regexp.MustCompile(`[A-Za-z]:[\\/]` + "Users" + `[\\/][^\\/\s"']+`)
	reLongPhone = regexp.MustCompile(`\b1[3-9]\d[\s\-]?\d{4}[\s\-]?\d{4}\b|\+[1-9]\d{0,2}[\s\-]?\(?\d{2,4}\)?[\s\-]?\d{3,4}[\s\-]?\d{3,4}`)
	// file:// URLs carry a whole local path (often with the user name in it).
	reFileURL = regexp.MustCompile(`(?i)file:/{2,3}[^\s"'<>)]+`)
	// Password-looking text: "password=abc", "pwd: abc", "密码：abc", "token=...", and the quoted
	// shapes password="a b", password: 'abc', {"password": "abc"}.
	rePassword = regexp.MustCompile(`(?i)(?:password|passwd|passphrase|pwd|secret|token|api[_\-]?key|密码|口令)["']?\s*[:=：]\s*(?:"[^"\n]*"|'[^'\n]*'|[^\s,;，；"']+)`)
	// Recovery shares from key-split: "1-" .. "3-" followed by 64 hex digits.
	reShare     = regexp.MustCompile(`(?i)\b[1-3]\s?-\s?[0-9a-f]{64}\b`)
	reSecretKey = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|` + "gh" + `p_[A-Za-z0-9]{20,}|` + "github_" + `pat_[A-Za-z0-9_]{20,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z\-_]{20,})\b`)
)

// sanitizeForWisdom strips personal identifiers (emails, Unix/Windows paths,
// domestic/international phone numbers, file:// URLs, password-looking text,
// 2-of-3 recovery shares and common API tokens) before exporting
// a user-selected wisdom or negative-knowledge capsule for Medium/Large XYZ.
func sanitizeForWisdom(s string) string {
	s = reSecretKey.ReplaceAllString(s, "[redacted-secret]")
	s = reShare.ReplaceAllString(s, "[redacted-secret]")
	s = rePassword.ReplaceAllString(s, "[redacted-secret]")
	s = reFileURL.ReplaceAllString(s, "[redacted-path]")
	s = reEmail.ReplaceAllString(s, "[redacted-email]")
	s = reUnixHome.ReplaceAllString(s, "[redacted-path]")
	s = reWinHome.ReplaceAllString(s, "[redacted-path]")
	s = reLongPhone.ReplaceAllString(s, "[redacted-phone]")
	return strings.TrimSpace(s)
}

// buildWisdomCapsule distills ONLY user-selected encrypted records into a privacy-stripped
// Markdown/template capsule ready to share with a team (Medium XYZ) or public repo (Large XYZ).
func buildWisdomCapsule(dir string, key [32]byte, ids []string) (string, error) {
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# XYZ 经验胶囊（已遮常见样式 · 可反哺中 XYZ / 大 XYZ · 原件仍锁在本地）\n\n")
	b.WriteString("- 适用前提：仅含本人勾选的条目，已遮常见样式（看得出的邮箱、手机号、本机路径、密码样式和恢复份额；遮不全，复制给别人或 AI 前请自己再看一遍）\n")
	b.WriteString("- 证伪条件：请补充一条能证明旧做法失败、新做法通过的最小反例\n\n")
	b.WriteString("## 提炼条目\n")
	count := 0
	for _, id := range ids {
		r, ok := byID[id]
		if !ok {
			continue
		}
		count++
		clean := sanitizeForWisdom(strings.ReplaceAll(r["text"], "\n", " "))
		fmt.Fprintf(&b, "- [%s | %s | id:%s] %s\n", r["source"], r["role"], id[:12], clean)
	}
	if count == 0 {
		return "", errUnknown
	}
	return b.String(), nil
}

// buildFailedLessonCapsule distills user-selected encrypted records into a privacy-redacted,
// falsifier-enforced Negative-Knowledge (FailedLesson) capsule ready for Tri-Spiral FailedLessons.
func buildFailedLessonCapsule(dir string, key [32]byte, ids []string) (string, error) {
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("# XYZ 负知识避坑胶囊（xyz.failed_lesson.v1 · 已遮常见样式，仍请自己再看一遍）\n\n")
	b.WriteString("- 协议定位：记录已验证的踩坑/死胡同/反例，防止 83 亿人与 AI 重复消耗\n")
	b.WriteString("- 遮蔽范围：已遮常见样式（看得出的邮箱、手机号、本机路径、密码样式和恢复份额；遮不全），复制给别人或 AI 前请自己再看一遍；原件仍留在本地 .xyze\n")
	b.WriteString("- 必备证伪条件（Falsifier）：请写明「在什么前提下此避坑结论会失效」\n")
	b.WriteString("- 禁止重踩规则（Do-Not-Repeat）：可直接转化为回归测试或断言\n\n")
	b.WriteString("## 踩坑记录（已遮常见样式）\n")
	count := 0
	for _, id := range ids {
		r, ok := byID[id]
		if !ok {
			continue
		}
		count++
		clean := sanitizeForWisdom(strings.ReplaceAll(r["text"], "\n", " "))
		fmt.Fprintf(&b, "- [%s | %s | id:%s] %s\n", r["source"], r["role"], id[:12], clean)
	}
	if count == 0 {
		return "", errUnknown
	}
	return b.String(), nil
}

func folderExtOK(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".jsonl", ".json", ".zip":
		return true
	}
	return false
}

// readFolderEntry reads one supported file. note, when set, is shown to the
// person (a file left out and why); a non-nil err means no records came from it.
func readFolderEntry(source, srcDir string, e os.DirEntry, seats seatIndex) (rows []record, note string, err error) {
	p := filepath.Join(srcDir, e.Name())
	fi, err := e.Info()
	if err != nil || fi.Size() <= 0 {
		return nil, "", errFormat
	}
	if strings.ToLower(filepath.Ext(e.Name())) == ".zip" {
		// Read from disk: only conversations*.json is unzipped, so the zip itself can be large.
		rows, err = parseExportZipFile(source, p, fi.Size(), seats)
		if err != nil {
			note = e.Name() + ": " + err.Error() + "\n"
		}
		return rows, note, err
	}
	if fi.Size() > maxExportJSON {
		// 候选措辞
		return nil, fmt.Sprintf("没存：%s 有 %d MB，超过一次能读的 %d MB；原文件没动。 / Skipped %s (%d MB): over the %d MB limit; your original is untouched.\n", e.Name(), fi.Size()>>20, maxExportJSON>>20, e.Name(), fi.Size()>>20, maxExportJSON>>20), errFormat
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, "", err
	}
	rows, err = parseDirectInput(source, e.Name(), raw, seats)
	return rows, "", err
}

// kindCounts lists the sources found, like "chatgpt:3,text:1", in name order.
func kindCounts(rows []record) string {
	n := map[string]int{}
	for _, r := range rows {
		n[r["source"]]++
	}
	names := make([]string, 0, len(n))
	for k := range n {
		names = append(names, k)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, k := range names {
		parts[i] = fmt.Sprintf("%s:%d", k, n[k])
	}
	return strings.Join(parts, ",")
}

// readFolderEntries reads every supported file in one folder listing; notes say which were left out and why.
func readFolderEntries(source, srcDir string, entries []os.DirEntry, seats seatIndex) (all []record, notes []string, filesRead, unsupported int) {
	inside := 0
	for _, e := range entries {
		// Hidden files such as .DS_Store belong to the system, not to the person.
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() {
			inside++
			continue
		}
		if !folderExtOK(e.Name()) {
			unsupported++
			continue
		}
		rows, note, err := readFolderEntry(source, srcDir, e, seats)
		if note != "" {
			notes = append(notes, note)
		}
		if errors.Is(err, errNotText) {
			unsupported++
		}
		if err != nil {
			if note == "" && !errors.Is(err, errNotText) { // never leave a file out without a word
				notes = append(notes, fmt.Sprintf("没存：%s 里没有读到文字。 / Skipped %s: no text could be read from it.\n", e.Name(), e.Name()))
			}
			continue
		}
		filesRead++
		all = append(all, rows...)
	}
	if inside > 0 {
		notes = append(notes, fmt.Sprintf("里面还有 %d 个文件夹，没有进去；想存的话，对它们各运行一次。 / %d folders inside were not opened; run this once for each one you want.\n", inside, inside))
	}
	return all, notes, filesRead, unsupported
}

// importFolderToDir batch-ingests all supported .md/.txt/.jsonl/.json files inside srcDir
// (non-recursive by default for safety) into an auto-sharded encrypted multi-volume vault.
func importFolderToDir(ref vaultRef, srcDir, source string, key [32]byte, out io.Writer) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	seats := seatIndex{}
	all, notes, filesRead, unsupported := readFolderEntries(source, srcDir, entries, seats)
	for _, n := range notes {
		if _, err := io.WriteString(out, n); err != nil {
			return err
		}
	}
	if unsupported > 0 {
		if _, err := fmt.Fprintf(out, "跳过了 %d 个不支持的文件（音频、图片等），它们没有存进来。 / Skipped %d unsupported file(s) such as audio or images; they were not saved.\n", unsupported, unsupported); err != nil {
			return err
		}
	}
	if len(all) == 0 {
		return errFormat
	}
	res, err := ingestRecords(ref.dir, key, all, maxRecords, false, seats)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(out, "files=%d added=%d skipped=%d volumes_written=%d unsupported=%d recognised=%s", filesRead, res.Added, res.Skipped, res.Written, unsupported, kindCounts(all)); err != nil {
		return err
	}
	if res.Enriched > 0 {
		// 候选措辞：补的内容写进了一个新卷，旧卷没动。
		if _, err = fmt.Fprintf(out, " enriched=%d", res.Enriched); err != nil {
			return err
		}
	}
	if _, err = fmt.Fprintln(out); err == nil {
		warn(res.blockedNotice(ref))
	}
	return err
}
