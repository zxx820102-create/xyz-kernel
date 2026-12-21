package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestStudioKeySplitHeirloomCardsAndSelfDrill(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	tok := "key-drill-tok"
	h := newStudioHandler(dir, key, tok)

	req := httptest.NewRequest(http.MethodPost, "/api/key/split", nil)
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Scheme           string         `json:"scheme"`
		Shares           []string       `json:"shares"`
		SelfDrillOK      bool           `json:"self_drill_ok"`
		DrillPairsPassed int            `json:"drill_pairs_passed"`
		Cards            []heirloomCard `json:"cards"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode split response: %v", err)
	}
	if !resp.SelfDrillOK || resp.DrillPairsPassed != 3 || len(resp.Shares) != 3 || len(resp.Cards) != 3 {
		t.Fatalf("unexpected heirloom drill response: %+v", resp)
	}
	// M4b: each card index must strictly match its corresponding share order.
	for i, c := range resp.Cards {
		if c.Index != i+1 || c.Share != resp.Shares[i] {
			t.Fatalf("card %d index/share mismatch: got %+v want share=%s", i, c, resp.Shares[i])
		}
	}
	if !strings.Contains(resp.Cards[1].Tip, "--key") || !strings.Contains(resp.Cards[1].Tip, "没有库的备份") {
		t.Fatalf("R64/R65: card 2 tip must include --key and vault backup requirement, got %q", resp.Cards[1].Tip)
	}
	if !strings.Contains(resp.Cards[2].Tip, "没有库备份") {
		t.Fatalf("R65: card 3 tip must mention vault backup requirement, got %q", resp.Cards[2].Tip)
	}

	// Verify recovery endpoint also accepts cards[0] + cards[2] (simulating card #2 lost).
	body, _ := json.Marshal(map[string]string{
		"share_a": resp.Cards[0].Share,
		"share_b": resp.Cards[2].Share,
	})
	vReq := httptest.NewRequest(http.MethodPost, "/api/key/verify-recovery", bytes.NewReader(body))
	vReq.Host = "127.0.0.1:8798"
	vReq.Header.Set("X-XYZ-Memory-Token", tok)
	vRec := httptest.NewRecorder()
	h.ServeHTTP(vRec, vReq)
	if vRec.Code != http.StatusOK {
		t.Fatalf("verify-recovery failed: %d %s", vRec.Code, vRec.Body.String())
	}
	var vResp map[string]bool
	if err := json.Unmarshal(vRec.Body.Bytes(), &vResp); err != nil || !vResp["matched"] {
		t.Fatalf("expected matched=true, got %s", vRec.Body.String())
	}
}

func TestVerifyAll2Of3RecoveryPairsRejectsCorruptShare(t *testing.T) {
	var key, wrongKey [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(wrongKey[:]); err != nil {
		t.Fatal(err)
	}
	shares, err := splitKey2Of3(key)
	if err != nil {
		t.Fatal(err)
	}
	// M1: corrupting the 3rd share specifically MUST fail self-drill.
	bad3 := shares
	bad3[2] = "corrupt-share-3"
	if _, ok := verifyAll2Of3RecoveryPairs(key, bad3); ok {
		t.Fatalf("expected corrupt 3rd share to fail self-drill")
	}
	// M2b: comparing valid shares against a DIFFERENT key MUST fail self-drill.
	if _, ok := verifyAll2Of3RecoveryPairs(wrongKey, shares); ok {
		t.Fatalf("expected mismatched target key to fail self-drill")
	}
}

func TestStudioKeySplitRefusesToEmitSharesWhenSelfDrillFails(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	_, _ = rand.Read(key[:])
	tok := "drill-fail-tok"
	h := newStudioHandler(dir, key, tok)

	orig := keySplitSelfDrillFn
	keySplitSelfDrillFn = func([32]byte, [3]string) (int, bool) { return 1, false }
	defer func() { keySplitSelfDrillFn = orig }()

	req := httptest.NewRequest(http.MethodPost, "/api/key/split", nil)
	req.Host = "127.0.0.1:8798"
	req.Header.Set("X-XYZ-Memory-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("M3: expected 500 when self-drill fails, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if regexp.MustCompile(`[123]-[0-9a-f]{64}`).MatchString(body) || strings.Contains(body, `"shares"`) || strings.Contains(body, `"cards"`) {
		t.Fatalf("M7: 500 error body leaked shares or cards: %s", body)
	}
}
