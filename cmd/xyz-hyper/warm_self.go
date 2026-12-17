package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

// The browser keeps the sealed note. No note, even encrypted, enters
// CareNodeState, public sync, the pocket export, or a mutual-aid counter.
type warmSelfCare struct {
	node *core.P2PCareNode
	key  [32]byte
	now  func() time.Time
}

func localWarmRequest(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = strings.Trim(r.Host, "[]")
	}
	if host != "localhost" && !net.ParseIP(host).IsLoopback() {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return r.Header.Get("Origin") == scheme+"://"+r.Host
}

// Bind the capability to a specific locally submitted wish, not a display
// name. Demo and synchronized wishes never get a browser capability.
func (c warmSelfCare) token(w core.CareWish) string {
	mac := hmac.New(sha256.New, c.key[:])
	mac.Write([]byte("warm-self/v1\x00" + w.AuthorID + "\x00" + w.ID))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (c warmSelfCare) authorized(r *http.Request, w core.CareWish) bool {
	return hmac.Equal([]byte(r.Header.Get("X-Warm-Self")), []byte(c.token(w)))
}

type selfRequest struct {
	WishID string `json:"wish_id"`
	Text   string `json:"text"`
	Sealed []byte `json:"sealed"`
}

type selfResponse struct {
	Sealed  []byte    `json:"sealed,omitempty"`
	ReadyAt time.Time `json:"ready_at"`
	Text    string    `json:"text,omitempty"`
}

var errSelfNote = errors.New("无法打开这句留给自己的话")

func (c warmSelfCare) exchange(q selfRequest, w core.CareWish) (selfResponse, error) {
	// Domain separation: the browser capability cannot decrypt the envelope.
	mac := hmac.New(sha256.New, c.key[:])
	mac.Write([]byte("warm-note/v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return selfResponse{}, err
	}
	box, err := cipher.NewGCM(block)
	if err != nil {
		return selfResponse{}, err
	}
	aad := []byte(c.token(w))
	if len(q.Sealed) > 0 {
		return openSelfNote(box, q.Sealed, aad, c.now())
	}
	if w.Status != "open" || w.OfferBy != "" {
		return selfResponse{}, errors.New("这份愿已经有了回应")
	}
	note, err := healing.LeaveForSelf(q.Text, c.now())
	if err != nil {
		return selfResponse{}, err
	}
	raw, err := json.Marshal(note)
	if err != nil {
		return selfResponse{}, err
	}
	nonce := make([]byte, box.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return selfResponse{}, err
	}
	return selfResponse{Sealed: box.Seal(nonce, nonce, raw, aad), ReadyAt: note.ReadyAt}, nil
}

func openSelfNote(box cipher.AEAD, sealed, aad []byte, now time.Time) (selfResponse, error) {
	n := box.NonceSize()
	if len(sealed) < n+box.Overhead() {
		return selfResponse{}, errSelfNote
	}
	raw, err := box.Open(nil, sealed[:n], sealed[n:], aad)
	var note healing.SelfNote
	if err != nil || json.Unmarshal(raw, &note) != nil {
		return selfResponse{}, errSelfNote
	}
	text, err := note.ReturnToSelf(now)
	return selfResponse{Text: text, ReadyAt: note.ReadyAt}, err
}

func (c warmSelfCare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost || !localWarmRequest(r) {
		http.Error(w, "仅在本机可用", 403)
		return
	}
	var q selfRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&q) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	snap, _ := c.node.Snapshot()
	wish, ok := snap.Wishes[q.WishID]
	if !ok || wish.ID != q.WishID || wish.AuthorID != snap.NodeID || !c.authorized(r, wish) {
		http.Error(w, "仅限原来的浏览器", 403)
		return
	}
	res, err := c.exchange(q, wish)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
