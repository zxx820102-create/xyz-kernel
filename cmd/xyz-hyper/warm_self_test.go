package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

const selfSample = "only for later 372"

func localPost(t *testing.T, h http.Handler, path, token string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
	r.Host = "127.0.0.1:8788"
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("Origin", "http://"+r.Host)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Warm-Self", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != want {
		t.Fatalf("%s status %d, want %d", path, rec.Code, want)
	}
	return rec
}

func selfApp(t *testing.T, dir string, now *time.Time) http.Handler {
	t.Helper()
	h, err := newWarmAppWithClock(dir, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func localWish(t *testing.T, h http.Handler) (core.CareWish, string) {
	t.Helper()
	rec := localPost(t, h, "/api/wish", "", map[string]string{"text": "public sample"}, 200)
	var w core.CareWish
	token := rec.Header().Get("X-Warm-Self")
	if json.Unmarshal(rec.Body.Bytes(), &w) != nil || w.ID == "" || token == "" {
		t.Fatal("missing local wish or token")
	}
	return w, token
}

func exchangeNote(t *testing.T, h http.Handler, token string, q selfRequest) selfResponse {
	t.Helper()
	rec := localPost(t, h, "/api/self", token, q, 200)
	var result selfResponse
	if json.Unmarshal(rec.Body.Bytes(), &result) != nil || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("bad response")
	}
	return result
}

func TestWarmSelfDelayRestartAndNoCredit(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1000000, 0).UTC()
	h := selfApp(t, dir, &now)
	w, token := localWish(t, h)
	before := warmState(t, h)
	note := exchangeNote(t, h, token, selfRequest{WishID: w.ID, Text: selfSample})
	if len(note.Sealed) == 0 || bytes.Contains(note.Sealed, []byte(selfSample)) || note.Text != "" || !note.ReadyAt.Equal(now.Add(24*time.Hour)) {
		t.Fatal("missing seal, disclosed text or wrong delay")
	}
	h = selfApp(t, dir, &now)
	read := selfRequest{WishID: w.ID, Sealed: note.Sealed}
	now = note.ReadyAt.Add(-time.Nanosecond)
	if got := exchangeNote(t, h, token, read); got.Text != "" {
		t.Fatal("early disclosure")
	}
	now = note.ReadyAt
	if got := exchangeNote(t, h, token, read); got.Text != selfSample {
		t.Fatal("not returned to owner")
	}
	after := warmState(t, h)
	for _, key := range []string{"love_index", "timebank_credits", "confirmed_helps", "my_credits", "warmth_text"} {
		if !reflect.DeepEqual(before[key], after[key]) {
			t.Errorf("%s changed", key)
		}
	}
	if after["confirmed_helps"] != float64(0) {
		t.Fatal("self counted")
	}
	checkSelfIsolation(t, h, dir, w.ID, token, note.Sealed)
}

func checkSelfIsolation(t *testing.T, h http.Handler, dir, id, token string, sealed []byte) {
	t.Helper()
	state := warmRequest(t, h, "GET", "/api/state", "", 200)
	sync := warmRequest(t, h, "POST", "/p2p/sync", "{}", 200)
	warmRequest(t, h, "GET", "/api/export.xyz", "", 200)
	out := t.TempDir()
	if n, err := core.UnpackCapsuleBranch(filepath.Join(dir, "exports", "my-sovereign-pocket.xyz"), "sovereign-pocket", out); err != nil || n != 1 {
		t.Fatal("pocket", n, err)
	}
	pocket, err := os.ReadFile(filepath.Join(out, "pocket", "care_state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{state, sync, string(pocket)} {
		if !strings.Contains(body, id) || strings.Contains(body, token) || strings.Contains(body, selfSample) || strings.Contains(body, base64.StdEncoding.EncodeToString(sealed)) {
			t.Fatal("unexpected shared state")
		}
	}
}

func TestWarmRejectsTokenSignedWithPublicConstant(t *testing.T) {
	now := time.Now()
	h := selfApp(t, t.TempDir(), &now)
	w, token := localWish(t, h)
	forged := warmSelfCare{key: oldPublicKey}.token(w)
	q := selfRequest{WishID: w.ID, Text: selfSample}
	localPost(t, h, "/api/self", forged, q, 403)
	valid := exchangeNote(t, h, token, q)
	now = valid.ReadyAt
	read := selfRequest{WishID: w.ID, Sealed: valid.Sealed}
	localPost(t, h, "/api/self", forged, read, 403)
	if exchangeNote(t, h, token, read).Text != selfSample {
		t.Fatal("valid token rejected")
	}
}

func TestWarmSelfRejectsTamperOtherWishAndAnswered(t *testing.T) {
	now := time.Now()
	h := selfApp(t, t.TempDir(), &now)
	w, token := localWish(t, h)
	other, otherToken := localWish(t, h)
	q := selfRequest{WishID: w.ID, Text: selfSample}
	localPost(t, h, "/api/self", "", q, 403)
	localPost(t, h, "/api/self", otherToken, q, 403)
	note := exchangeNote(t, h, token, q)
	localPost(t, h, "/api/self", otherToken, selfRequest{WishID: other.ID, Sealed: note.Sealed}, 400)
	note.Sealed[0] ^= 1
	localPost(t, h, "/api/self", token, selfRequest{WishID: w.ID, Sealed: note.Sealed}, 400)
	localPost(t, h, "/api/offer", "", map[string]string{"wish_id": w.ID, "message": "here"}, 200)
	localPost(t, h, "/api/self", token, q, 400)
}

func TestWarmSelfLocalOriginOnly(t *testing.T) {
	for _, tc := range []struct {
		peer, host, origin string
		allowed            bool
	}{
		{"127.0.0.1:3000", "localhost", "http://localhost", true},
		{"[::1]:3000", "[::1]:8788", "http://[::1]:8788", true},
		{"192.0.2.1:3000", "localhost", "http://localhost", false},
		{"127.0.0.1:3000", "localhost", "http://other.invalid", false},
		{"127.0.0.1:3000", "example.org", "http://example.org", false},
		{"127.0.0.1:3000", "localhost", "", false},
	} {
		r := httptest.NewRequest("POST", "/api/self", nil)
		r.RemoteAddr = tc.peer
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		if localWarmRequest(r) != tc.allowed {
			t.Errorf("origin %+v", tc)
		}
	}
}

func TestWarmHTTPEthicsAndVoluntaryPass(t *testing.T) {
	now := time.Now()
	h := selfApp(t, t.TempDir(), &now)
	bad := "Love cures."
	localPost(t, h, "/api/wish", "", map[string]string{"text": bad}, 400)
	w, token := localWish(t, h)
	for _, s := range []string{" ", strings.Repeat("a", healing.MaxWishRunes+1), bad} {
		localPost(t, h, "/api/self", token, selfRequest{WishID: w.ID, Text: s}, 400)
	}
	localPost(t, h, "/api/offer", "", map[string]string{"wish_id": w.ID, "message": bad}, 400)
	localPost(t, h, "/api/offer", "", map[string]string{"wish_id": w.ID, "message": "here"}, 200)
	localPost(t, h, "/api/confirm", token, map[string]string{"wish_id": w.ID, "gratitude": bad}, 400)
	localPost(t, h, "/api/confirm", token, map[string]string{"wish_id": w.ID, "gratitude": "thanks"}, 200)
	peer := selfApp(t, t.TempDir(), &now)
	dst, _ := localWish(t, peer)
	peerState := warmRequest(t, peer, "POST", "/p2p/sync", "{}", 200)
	warmRequest(t, h, "POST", "/p2p/sync", peerState, 200)
	q := map[string]string{"wish_id": dst.ID, "source": w.ID, "message": "onward"}
	localPost(t, h, "/api/offer", "", q, 403)
	rec := localPost(t, h, "/api/offer", token, q, 200)
	var result core.CareWish
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Status != "offered" || result.ID != dst.ID || result.ReceiptID != "" {
		t.Fatal("onward offer")
	}
	if warmState(t, h)["confirmed_helps"] != float64(0) {
		t.Fatal("pass or same-machine confirmation counted as real mutual aid")
	}
}

func TestWarmSyncCannotResetPassedHeart(t *testing.T) {
	now := time.Now()
	dir := t.TempDir()
	h := selfApp(t, dir, &now)
	src, token := localWish(t, h)
	localPost(t, h, "/api/offer", "", map[string]string{"wish_id": src.ID}, 200)
	localPost(t, h, "/api/confirm", token, map[string]string{"wish_id": src.ID, "gratitude": "thanks"}, 200)

	syncPeer := func(wishes ...core.CareWish) core.CareNodeState {
		t.Helper()
		peer := core.CareNodeState{NodeID: "peer", Wishes: make(map[string]core.CareWish)}
		for _, w := range wishes {
			peer.Wishes[w.ID] = w
		}
		raw, err := json.Marshal(peer)
		if err != nil {
			t.Fatal(err)
		}
		var state core.CareNodeState
		body := warmRequest(t, h, "POST", "/p2p/sync", string(raw), 200)
		if err := json.Unmarshal([]byte(body), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	first := core.CareWish{ID: "first", AuthorID: "peer", Text: "one", Status: "open", Clock: 1}
	next := core.CareWish{ID: "next", AuthorID: "peer", Text: "two", Status: "open", Clock: 1}
	syncPeer(first, next)
	q := map[string]string{"wish_id": first.ID, "source": src.ID, "message": "onward"}
	localPost(t, h, "/api/offer", token, q, 200)
	saved := syncPeer().Wishes[src.ID]
	if saved.PassedTo != first.ID {
		t.Fatal("first pass missing")
	}
	stale := saved
	stale.Clock += 5
	stale.PassedTo = ""
	if got := syncPeer(stale).Wishes[src.ID]; got != saved {
		t.Errorf("sync changed local source: clock=%d passed_to=%q", got.Clock, got.PassedTo)
	}
	h = selfApp(t, dir, &now)
	q["wish_id"] = next.ID
	rec := localPost(t, h, "/api/offer", token, q, 400)
	state := syncPeer()
	if strings.TrimSpace(rec.Body.String()) != healing.ErrAlreadyPassed.Error() || state.Wishes[next.ID] != next || state.Wishes[src.ID] != saved {
		t.Fatal("expected duplicate rejection with both wishes intact")
	}
}
