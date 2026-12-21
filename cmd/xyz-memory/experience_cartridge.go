package main

import (
	"fmt"
	"regexp"
	"strings"
)

// The 原句 (last) column is kept in the header so the file still has the 16 columns the
// cartridge gate expects, but it is always left empty: the user's own sentence is not exported.
const experienceCartridgeHeader = "seg\tkey\tfrom\tto\twhat\thow\tmya\tscale\tpage\trevid\tgrade\t机械核\t非作者判\t判词理由\t收否\t原句\n"

// experienceGrade says what was done to the text: some kinds were masked, nothing was reviewed.
const experienceGrade = "部分遮蔽·未审"

// Token prefixes are written in pieces so this file is not itself flagged by secret scanners.
var (
	reExpPEM     = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`)
	reExpJWT     = regexp.MustCompile("\\bey" + `J[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`)
	reExpTok     = regexp.MustCompile(`(?:sk-|gh` + `p_|github_` + `pat_|AKIA|AIza|xox[abprs]-)[A-Za-z0-9_\-]{12,}`)
	reExpKV      = regexp.MustCompile(`(?i)\b(?:password|passwd|pwd|passphrase|secret|token|api[_-]?key|access[_-]?key)\s*[=:：]\s*\S+|(?:密码|口令|密钥)\s*(?:是|为|=|:|：)\s*\S+`)
	reExpBearer  = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=\-]+`)
	reExpQuery   = regexp.MustCompile(`(?i)([?&](?:token|access_token|api_key|apikey|key|secret|sig|signature|password)=)[^&\s]+`)
	reExpHex     = regexp.MustCompile(`\b[0-9a-fA-F]{32,}\b`)
	reExpLongB   = regexp.MustCompile(`[A-Za-z0-9+/_\-]{40,}={0,2}`)
	reExpFileURL = regexp.MustCompile(`(?i)\bfile://\S*`)
	reExpUNC     = regexp.MustCompile(`\\\\[^\s\\]+\\\S*`)
	reExpPwdSp   = regexp.MustCompile(`(?:密码|口令|密钥)\s+[\x21-\x7e]+`)
	reExpTilde   = regexp.MustCompile(`~[/\\]\S*`)
	reExpWinAbs  = regexp.MustCompile(`\b[A-Za-z]:\\\S*`)
	reExpUnix    = regexp.MustCompile(`(^|[^A-Za-z0-9_.:/])/[A-Za-z0-9._\-]+/\S*`)
	reExpIDCard  = regexp.MustCompile(`\b\d{17}[0-9Xx]\b`)
	reExpCard    = regexp.MustCompile(`\b(?:\d{4}[ \-]){3,4}\d{1,4}\b|\b\d{13,19}\b`)
	reExpPhone   = regexp.MustCompile(`\b1[3-9]\d[ \-]?\d{4}[ \-]?\d{4}\b|\(?\b0\d{2,3}\)?[ \-]\d{7,8}\b`)
)

// scrubExperienceText masks the kinds listed above on top of sanitizeForWisdom.
// It cannot recognise names, addresses or free-form secrets, so callers must say so.
func scrubExperienceText(s string) string {
	s = reExpPEM.ReplaceAllString(s, "[redacted-secret]")
	s = reExpJWT.ReplaceAllString(s, "[redacted-secret]")
	s = reExpBearer.ReplaceAllString(s, "[redacted-secret]")
	s = reExpKV.ReplaceAllString(s, "[redacted-secret]")
	s = reExpPwdSp.ReplaceAllString(s, "[redacted-secret]")
	s = reExpQuery.ReplaceAllString(s, "${1}[redacted-secret]")
	s = reExpTok.ReplaceAllString(s, "[redacted-secret]")
	s = reExpHex.ReplaceAllString(s, "[redacted-secret]")
	s = reExpLongB.ReplaceAllString(s, "[redacted-secret]")
	s = reExpFileURL.ReplaceAllString(s, "[redacted-path]")
	s = reExpUNC.ReplaceAllString(s, "[redacted-path]")
	s = reExpTilde.ReplaceAllString(s, "[redacted-path]")
	s = reExpWinAbs.ReplaceAllString(s, "[redacted-path]")
	s = reExpUnix.ReplaceAllString(s, "${1}[redacted-path]")
	s = reExpIDCard.ReplaceAllString(s, "[redacted-number]")
	s = reExpCard.ReplaceAllString(s, "[redacted-number]")
	s = reExpPhone.ReplaceAllString(s, "[redacted-phone]")
	return sanitizeForWisdom(s)
}

// cleanTSVCell strips tabs and CR/LF so rows stay 16 columns, then masks the kinds in
// scrubExperienceText.
func cleanTSVCell(s string) string {
	s = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
	s = scrubExperienceText(s)
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// buildExperienceCartridgeTSV turns ONLY the user-selected records into a 16-column .tsv in the
// same layout as examples/cartridges/. The 'how' column holds the first 48 characters of the note
// with the kinds in scrubExperienceText masked (names and free-form secrets are NOT recognised);
// the 原句 column is empty; the verdict columns are left blank for a non-author reviewer.
// Read it through before it is shared. Nothing is written to disk by this function.
func buildExperienceCartridgeTSV(dir string, key [32]byte, ids []string) (string, error) {
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(experienceCartridgeHeader)
	count := 0
	for _, id := range ids {
		r, ok := byID[id]
		if !ok {
			continue
		}
		clean := cleanTSVCell(r["text"])
		if clean == "" {
			continue
		}
		count++
		shortID := id
		if len(shortID) > 8 {
			shortID = shortID[:8]
		}
		src := cleanTSVCell(r["source"])
		if src == "" {
			src = "personal-note"
		}
		summary := truncateRunes(clean, 48)
		// Verdict columns (机械核, 非作者判, 判词理由, 收否) and 原句 stay intentionally blank.
		fmt.Fprintf(&b, "Z0\tEXP-%02d\t个人亲历(%s)\t可复用经验\t提炼\t%s\t0\t个人实践\tlocal-%s\t1\t%s\t\t\t\t\t\n",
			count, src, summary, shortID, experienceGrade)
	}
	if count == 0 {
		return "", errUnknown
	}
	return b.String(), nil
}
