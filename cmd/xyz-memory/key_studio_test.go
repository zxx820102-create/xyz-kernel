package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	shares, err := splitKey2Of3(key)
	if err != nil {
		t.Fatal(err)
	}
	shares[1] = "corrupt-share"
	if _, ok := verifyAll2Of3RecoveryPairs(key, shares); ok {
		t.Fatalf("expected corrupt share to fail self-drill")
	}
}
