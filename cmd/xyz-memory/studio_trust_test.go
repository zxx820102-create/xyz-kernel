package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestStudioTrustProofEmptyValidAndTampered(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	tok := "test-trust-token"
	h := newStudioHandler(dir, key, tok)

	// Unauthenticated request must be rejected.
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/trust", nil)
	reqUnauth.Host = "127.0.0.1:8798"
	recUnauth := httptest.NewRecorder()
	h.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recUnauth.Code)
	}

	getTrust := func() studioTrustProof {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/trust", nil)
		req.Host = "127.0.0.1:8798"
		req.Header.Set("X-XYZ-Memory-Token", tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var p studioTrustProof
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatalf("decode trust proof: %v", err)
		}
		return p
	}

	// 1. Empty vault is verified and clean.
	p0 := getTrust()
	if !p0.VerifiedOK || !p0.LoopbackOnly || p0.Volumes != 0 || p0.Records != 0 {
		t.Fatalf("unexpected empty trust proof: %+v", p0)
	}

	// 2. Write one real encrypted record and verify.
	rows, err := parseDirectInput("text", "first-star.md", []byte("我的记忆属于我自己"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(dir, key, rows, maxRecords, true); err != nil {
		t.Fatal(err)
	}
	p1 := getTrust()
	if !p1.VerifiedOK || p1.Volumes != 1 || p1.VerifiedVolumes != 1 || p1.FailedVolumes != 0 || p1.Records != 1 {
		t.Fatalf("unexpected valid trust proof: %+v", p1)
	}

	// 3. Flip 1 byte in the encrypted volume — trust proof MUST fail closed.
	vols, err := listVaultVolumes(dir)
	if err != nil || len(vols) != 1 {
		t.Fatalf("expected 1 volume, got %v (%v)", vols, err)
	}
	raw, err := os.ReadFile(vols[0])
	if err != nil || len(raw) < 20 {
		t.Fatalf("read volume: %v", err)
	}
	raw[len(raw)-5] ^= 0xFF
	if err := os.WriteFile(vols[0], raw, 0o600); err != nil {
		t.Fatal(err)
	}
	p2 := getTrust()
	if p2.VerifiedOK || p2.FailedVolumes != 1 || p2.VerifiedVolumes != 0 {
		t.Fatalf("expected tamper detection failure, got %+v", p2)
	}
}

func TestStudioRootIncludesTrustAndWelcomeOverlay(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	tok := "root-check-token"
	h := newStudioHandler(dir, key, tok)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "xyzTrustDock") || !strings.Contains(body, "/api/trust") {
		t.Fatalf("root HTML missing trust & welcome overlay")
	}
}
