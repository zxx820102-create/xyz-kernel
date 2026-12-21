package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandleStudioShutdownAuthAndGracefulStop(t *testing.T) {
	stopped := make(chan struct{}, 1)
	h := newStudioHandler(t.TempDir(), [32]byte{1}, "tok-secret-123", func() {
		stopped <- struct{}{}
	})

	// 1. Unauthenticated POST is rejected with 401.
	reqNoAuth := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8798/api/shutdown", bytes.NewReader([]byte(`{}`)))
	reqNoAuth.Header.Set("Content-Type", "application/json")
	reqNoAuth.Header.Set("Origin", "http://127.0.0.1:8798")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, reqNoAuth)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated shutdown want 401, got %d", rec.Code)
	}

	// 2. GET with valid auth cookie is rejected with 401 by requireStudioAuth.
	reqGet := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8798/api/shutdown", nil)
	reqGet.AddCookie(&http.Cookie{Name: studioCookieName, Value: "tok-secret-123"})
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusUnauthorized {
		t.Fatalf("GET shutdown want 401, got %d", recGet.Code)
	}

	// 2b. Cross-port Origin is rejected with 403.
	reqCross := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8798/api/shutdown", bytes.NewReader([]byte(`{}`)))
	reqCross.AddCookie(&http.Cookie{Name: studioCookieName, Value: "tok-secret-123"})
	reqCross.Header.Set("Content-Type", "application/json")
	reqCross.Header.Set("Origin", "http://127.0.0.1:9999")
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("cross-origin shutdown want 403, got %d", recCross.Code)
	}

	// 3. Authenticated same-origin POST succeeds and triggers onStop once.
	reqOK := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8798/api/shutdown", bytes.NewReader([]byte(`{}`)))
	reqOK.AddCookie(&http.Cookie{Name: studioCookieName, Value: "tok-secret-123"})
	reqOK.Header.Set("Content-Type", "application/json")
	reqOK.Header.Set("Origin", "http://127.0.0.1:8798")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), `"stopping"`) {
		t.Fatalf("valid shutdown want 200 stopping, got %d %s", recOK.Code, recOK.Body.String())
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("onStop callback was not invoked")
	}

	// 4. The reply tells the page how to open Studio again (full path, not a bare name).
	var reply map[string]any
	if err := json.Unmarshal(recOK.Body.Bytes(), &reply); err != nil {
		t.Fatalf("shutdown reply is not JSON: %v", err)
	}
	for _, k := range []string{"message_zh", "message_en"} {
		if m, _ := reply[k].(string); !strings.Contains(m, "start") && !strings.Contains(m, "图标") && !strings.Contains(m, "icon") {
			t.Fatalf("reply %s does not say how to start again: %q", k, m)
		}
	}
}
