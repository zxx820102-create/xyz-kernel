package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

func buildHandoffExcerpt(dir string, key [32]byte, ids []string) (string, error) {
	snap, err := defaultVaultCache.snapshot(dir, key)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(handoffExcerptHeader)
	count := 0
	for _, id := range ids {
		r, ok := snap.byID[id]
		if !ok {
			continue
		}
		count++
		// Every field goes through the same masking as the lesson capsules: the
		// source can be a file path, the text can hold a phone number or a password.
		// The date tells which of two sentences is newer; "changed later" that it no longer counts.
		title := ""
		if r["title"] != "" {
			title = " | 《" + sanitizeForWisdom(r["title"]) + "》"
		}
		fmt.Fprintf(&b, "- [%s | %s | id:%s | %s%s%s] %s\n", sanitizeForWisdom(r["source"]), sanitizeForWisdom(r["role"]), id[:12], mcpWhen(snap, id), title, mcpStanding(snap, id),
			sanitizeForWisdom(strings.ReplaceAll(r["text"], "\n", " ")))
	}
	if count == 0 {
		return "", errUnknown
	}
	return b.String(), nil
}

// handoffExcerptHeader says what the masking does and does not do. It must not claim
// the text is safe: the patterns only catch what looks like an email, phone number,
// local path, password or recovery share.
const handoffExcerptHeader = "# XYZ 交接摘录（仅含本人勾选条目）：会遮住看得出的邮箱、手机号、本机路径、密码样式和恢复份额；复制给别人或 AI 前请自己再看一遍\n" +
	"# Handoff excerpt (ticked entries only): masks emails, phone numbers, local paths, password-like text and recovery shares it can recognise; read it again yourself before copying it to anyone or to an AI\n\n"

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
