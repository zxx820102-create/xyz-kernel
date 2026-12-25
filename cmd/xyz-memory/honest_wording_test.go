package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// The vault stays on this computer, but whatever an AI reads through MCP goes
// to that AI's service. Wording must not claim otherwise.
var falseUploadClaims = []string{"零上传", "Zero-Upload", "原件永不上传", "Originals never leave", "0 B 上传", "0 B uploaded", "without uploading raw history", "原件永远不离开", "只把你点头的内容", "exact approved context", "Zero-Cloud", "never leave your device"}

func TestStudioWordingHonest(t *testing.T) {
	for _, s := range falseUploadClaims {
		if strings.Contains(studioHTML, s) {
			t.Errorf("Studio still claims %q", s)
		}
	}
	for _, s := range []string{"数据存在本机；你让 AI 读到的内容会发给那家 AI 服务", "what you let the AI read is sent to that AI service"} {
		if strings.Count(studioHTML, s) < 1 {
			t.Errorf("Studio misses %q", s)
		}
	}
}

func TestReadmeWordingHonest(t *testing.T) {
	for _, name := range []string{"../../README.md", "../../README.zh-CN.md"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range falseUploadClaims {
			if strings.Contains(string(raw), s) {
				t.Errorf("%s still claims %q", name, s)
			}
		}
		if !strings.Contains(string(raw), "AI 读到的内容会发给那家 AI 服务") && !strings.Contains(string(raw), "sent to that AI's service") {
			t.Errorf("%s does not say what leaves the computer", name)
		}
	}
}

func TestCapabilityCardHonest(t *testing.T) {
	h := newStudioHandler(t.TempDir(), [32]byte{}, "test-token")
	req := studioTestRequest(http.MethodGet, "/api/capabilities", nil)
	req.Header.Set("X-XYZ-Memory-Token", "test-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var card struct {
		Capabilities map[string]any `json:"capabilities"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &card) != nil {
		t.Fatalf("capability card: %d", rec.Code)
	}
	c := card.Capabilities
	for _, gone := range []string{"zero_cloud_upload", "local_only"} {
		if _, ok := c[gone]; ok {
			t.Errorf("card still reports %s", gone)
		}
	}
	if c["vault_stored_locally"] != true || c["ai_reads_sent_to_ai_service"] != true || c["read_only_mcp"] != false || c["mcp_proposals_need_owner"] != true ||
		c["mcp_search_max_per_call"] != float64(mcpSearchMaxPerCall) || c["mcp_session_max_distinct"] != float64(mcpSessionMaxDistinct) {
		t.Errorf("card does not match behavior: %v", c)
	}
}

// The key notice must not promise that an AI cannot run key-split: an AI with
// terminal access can, and then the shares go to that AI service.
func TestKeyNoticeHonest(t *testing.T) {
	notice := newKeyNotice("/tmp/fake/owner.key")
	for _, s := range []string{"AI 代劳不了", "cannot do it for you"} {
		if strings.Contains(notice, s) {
			t.Errorf("key notice still claims %q", s)
		}
	}
	for _, s := range []string{"别让 AI 代劳", "就会发给那家 AI 服务", "not through an AI", "sent to that AI service"} {
		if !strings.Contains(notice, s) {
			t.Errorf("key notice misses %q", s)
		}
	}
	for _, name := range []string{"../../README.md", "../../README.zh-CN.md"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "Only you can confirm a deletion") || strings.Contains(string(raw), "删除只能由你本人") {
			t.Errorf("%s still says only the person can delete", name)
		}
	}
}

// The release bundle's README-START.txt sits next to "Connect My AI".
func TestReleaseBundleWordingHonest(t *testing.T) {
	raw, err := os.ReadFile("../../scripts/release_bundle.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range falseUploadClaims {
		if strings.Contains(string(raw), s) {
			t.Errorf("release bundle still claims %q", s)
		}
	}
	if !strings.Contains(string(raw), "what you let the AI read is sent to that AI service") {
		t.Error("release bundle does not say what leaves the computer")
	}
}

// The handoff text reaches the AI; it should ask the AI to pass it on.
func TestForgetHandoffAsksAIToHandOver(t *testing.T) {
	text := mcpForgetHandoff("fake-id", true)
	for _, s := range []string{"不要替本人运行", "do not run them yourself"} {
		if !strings.Contains(text, s) {
			t.Errorf("handoff misses %q", s)
		}
	}
}

// LICENSE is the source of truth; the README badges must name the same license.
func TestReadmeLicenseBadgeMatchesLicense(t *testing.T) {
	lic, err := os.ReadFile("../../LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(strings.Join(strings.Fields(string(lic)), " "), "Apache License Version 2.0") {
		t.Fatal("LICENSE is no longer Apache-2.0; update this test and the badges together")
	}
	const badge = "[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)"
	for _, name := range []string{"../../README.md", "../../README.zh-CN.md"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), badge) || strings.Contains(string(raw), "License-MIT") {
			t.Errorf("%s license badge does not match LICENSE", name)
		}
	}
}
