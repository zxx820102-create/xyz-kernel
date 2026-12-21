package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// 页面在本地先拦下超限文件时，也要给出同一条可粘贴的命令（带这个库的真实路径），
// 不能只说「命令见 README」。
func TestStudioImportHelpGivesPastableCommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	h := newStudioHandler(dir, [32]byte{31}, "tok-help-1234567890")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, studioTestRequest(http.MethodGet, "/api/import-help", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: %d", rec.Code)
	}
	ck := studioLogin(t, h, "tok-help-1234567890")
	req := studioTestRequest(http.MethodGet, "/api/import-help", nil)
	req.AddCookie(ck)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, "import-folder") || !strings.Contains(body, shellQuote(dir)) {
		t.Fatalf("help: %d %q", rec.Code, body)
	}
}

func TestStudioPageAsksServerForTheTooBigCommand(t *testing.T) {
	if !strings.Contains(studioScript, "/api/import-help") {
		t.Fatal("the page must fetch /api/import-help when a file is over the limit")
	}
	if strings.Contains(studioScript, "命令见 README") {
		t.Fatal("the page still sends people to the README for the command")
	}
}

// 页面写的上限和服务端写的上限要是同一个数（zip 约 47 MB）。
func TestTooBigZipLimitSameInPageAndServer(t *testing.T) {
	msg := tooBigMessage("/x/vault")
	if !strings.Contains(msg, "约 47 MB") || strings.Contains(msg, "48 MB") {
		t.Fatalf("server says a different zip limit than the page: %q", msg)
	}
}
