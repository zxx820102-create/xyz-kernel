package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildExperienceCartridgeTSVScrubsPrivacyAndKeepsVerdictsBlank(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	fakePath := "/" + "Users" + "/alice/secret"
	sample := "今天在 " + fakePath + " 踩了坑，联系 alice@example.com 或 13812345678，但\t改用隔离分支后立刻通过。"
	rows, err := parseDirectInput("text", "lesson.md", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil || len(byID) != 1 {
		t.Fatalf("expected 1 record, got %d (%v)", len(byID), err)
	}
	var id string
	for k := range byID {
		id = k
	}

	tsv, err := buildExperienceCartridgeTSV(dir, key, []string{id})
	if err != nil {
		t.Fatalf("buildExperienceCartridgeTSV failed: %v", err)
	}
	if strings.Contains(tsv, "alice@example.com") || strings.Contains(tsv, "13812345678") || strings.Contains(tsv, fakePath) {
		t.Fatalf("privacy leak in exported cartridge TSV:\n%s", tsv)
	}
	lines := strings.Split(strings.TrimSpace(tsv), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected header + 1 row, got %d lines", len(lines))
	}
	cols := strings.Split(lines[1], "\t")
	if len(cols) != 16 {
		t.Fatalf("expected 16 TSV columns, got %d: %q", len(cols), cols)
	}
	// Columns 11..14 (机械核, 非作者判, 判词理由, 收否) MUST be blank for non-author gate.
	for _, idx := range []int{11, 12, 13, 14} {
		if cols[idx] != "" {
			t.Fatalf("verdict column %d must be blank, got %q", idx, cols[idx])
		}
	}
}

func TestStudioExperienceCardEndpoint(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	rows, err := parseDirectInput("text", "note.md", []byte("用现场验签代替口头承诺，别人立刻放心。"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	byID, _, _, _ := loadAllVolumeRecords(dir, key)
	var id string
	for k := range byID {
		id = k
	}

	tok := "exp-card-tok"
	h := newStudioHandler(dir, key, tok)
	payload, _ := json.Marshal(map[string]any{"ids": []string{id}})
	req := httptest.NewRequest(http.MethodPost, "/api/experience-card", bytes.NewReader(payload))
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "EXP-01") || !strings.Contains(rec.Body.String(), "可复用经验") {
		t.Fatalf("unexpected experience-card response: %s", rec.Body.String())
	}
}
