package main

import (
	"fmt"
	"strings"
)

const experienceCartridgeHeader = "seg\tkey\tfrom\tto\twhat\thow\tmya\tscale\tpage\trevid\tgrade\t机械核\t非作者判\t判词理由\t收否\t原句\n"

// cleanTSVCell strips tabs, CR/LF, and personal identifiers so exported rows
// remain valid 16-column TSV without leaking emails, local paths, phones, or secrets.
func cleanTSVCell(s string) string {
	s = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
	s = sanitizeForWisdom(s)
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// buildExperienceCartridgeTSV converts ONLY user-selected encrypted records into a
// privacy-scrubbed, gate-compatible 16-column .tsv experience cartridge ready to
// share into examples/cartridges/ (with verdict columns strictly left blank so
// non-author review decides acceptance).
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
		quote := `"` + strings.ReplaceAll(truncateRunes(clean, 140), `"`, `'`) + `"`
		// Verdict columns (机械核, 非作者判, 判词理由, 收否) stay intentionally blank.
		fmt.Fprintf(&b, "Z0\tEXP-%02d\t个人亲历(%s)\t可复用经验\t提炼\t%s\t0\t个人实践\tlocal-%s\t1\t原句脱敏\t\t\t\t\t%s\n",
			count, src, summary, shortID, quote)
	}
	if count == 0 {
		return "", errUnknown
	}
	return b.String(), nil
}
