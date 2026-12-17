package kernel

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

// CareWish is a real human wish or mutual-aid request stored in a persistent P2P Care Node.
// Two-step anti-gaming care loop:
//  1. Helper offers real help with a message (OfferHelp -> Status="offered")
//  2. ONLY the wish-maker confirms help was genuinely received (ConfirmCareReceived -> Status="confirmed",
//     issuing an Ed25519 receipt, awarding +1.0 Timebank Credit to helper, and lifting the Love Index!)
type CareWish struct {
	ID            string        `json:"id"`
	AuthorID      string        `json:"author_id"`
	AuthorName    string        `json:"author_name"`
	Text          string        `json:"text"`
	CreatedAt     int64         `json:"created_at"`
	Status        string        `json:"status"` // "open", "offered", "confirmed"
	OfferBy       string        `json:"offer_by,omitempty"`
	OfferName     string        `json:"offer_name,omitempty"`
	OfferMessage  string        `json:"offer_message,omitempty"`
	OtherOffers   careOfferTail `json:"other_offers,omitempty"`
	GratitudeNote string        `json:"gratitude_note,omitempty"`
	FulfilledBy   string        `json:"fulfilled_by,omitempty"`
	HelperName    string        `json:"helper_name,omitempty"`
	PassedTo      string        `json:"passed_to,omitempty"` // destination of one voluntary onward offer
	ReceiptID     string        `json:"receipt_id,omitempty"`
	TimebankStake float64       `json:"timebank_stake,omitempty"` // optional mutual-aid credit pledged by wish-maker
	// AuthorPub and ReceiptSig (hex) carry the full Ed25519 material behind ReceiptID so any
	// peer can verify the maker's confirmation instead of trusting a synced counter.
	Clock      uint64 `json:"clock"`
	AuthorPub  string `json:"author_pub,omitempty"`
	ReceiptSig string `json:"receipt_sig,omitempty"`
}

// CareNodeState is the persistent, CRDT-syncable state of one sovereign human node.
type CareNodeState struct {
	NodeID          string              `json:"node_id"`
	DisplayName     string              `json:"display_name"`
	Wishes          map[string]CareWish `json:"wishes"`
	TimebankCredits map[string]float64  `json:"timebank_credits"` // real mutual-aid credits earned by helping others
	LoveIndex       float64             `json:"love_index"`
	SyncedPeers     int                 `json:"synced_peers"`
}

// P2PCareNode is a real, disk-persistent, peer-to-peer mutual-aid & healing node.
// Peers sync offers, receipts and timebank credits over HTTP/TCP.
// Each node retains authority over its own wishes.
type P2PCareNode struct {
	mu        sync.RWMutex
	dir       string
	statePath string
	pub       ed25519.PublicKey
	priv      ed25519.PrivateKey
	state     CareNodeState
}

func openCareIdentity(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		WarnLoosePrivateFile(path) // WINACL：Windows 上过宽只报警不拒启
		if len(raw) != ed25519.PrivateKeySize {
			return nil, ErrIdentityCorrupt
		}
		return ed25519.PrivateKey(raw), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	SecurePrivateFile(path) // WINACL：私钥写入前先收紧到只有当前用户
	if err := writeSyncClose(f, priv, 0600); err != nil {
		return nil, err
	}
	if err := syncDirectory(filepath.Dir(path)); err != nil {
		return nil, err
	}
	return priv, nil
}

// OpenP2PCareNode opens or creates a persistent sovereign node in `dir`, loading or generating
// a durable 0600 Ed25519 identity keypair so your cryptographic identity survives restarts!
func OpenP2PCareNode(dir, displayName string) (*P2PCareNode, error) {
	if err := MkdirPrivate(dir); err != nil {
		return nil, err
	}
	priv, err := openCareIdentity(filepath.Join(dir, "node_identity.key"))
	if err != nil {
		return nil, err
	}
	pub := priv.Public().(ed25519.PublicKey)
	nodeID := hex.EncodeToString(pub[:8])
	n := &P2PCareNode{
		dir:       dir,
		statePath: filepath.Join(dir, "care_node_state.json"),
		pub:       pub,
		priv:      priv,
		state: CareNodeState{
			NodeID:          nodeID,
			DisplayName:     displayName,
			Wishes:          make(map[string]CareWish),
			TimebankCredits: make(map[string]float64),
			LoveIndex:       100.0,
		},
	}
	saved, err := LoadStateJSON(n.statePath, func(s *CareNodeState) bool { return s.Wishes != nil })
	if err != nil {
		return nil, err
	}
	if saved != nil {
		if saved.TimebankCredits == nil {
			saved.TimebankCredits = make(map[string]float64)
		}
		n.state = *saved
	}
	return n, nil
}

// ErrTooLong：愿、互助留言、私信文本超过 MaxTextRunes 个字符（按 rune 数，不按字节）。
var ErrTooLong = errors.New("ERR_TOO_LONG")

// MaxTextRunes 是单条愿 / 互助留言 / 私信文本的字数上限。
const MaxTextRunes = 2000

func tooLong(s string) bool { return utf8.RuneCountInString(s) > MaxTextRunes }

// ErrCarePersist marks a write-to-disk failure (as opposed to a validation error) so callers can answer 5xx.
var ErrCarePersist = errors.New("care: persist failed")

func (n *P2PCareNode) persistLocked() error {
	raw, err := json.Marshal(n.state)
	if err != nil {
		return err
	}
	return atomicWriteFile(n.statePath, raw, 0o600)
}

// PostWish records a new human wish locally and persists it atomically to disk.
func (n *P2PCareNode) PostWish(authorName, text string) (CareWish, error) {
	if text == "" {
		return CareWish{}, fmt.Errorf("ERR_EMPTY_WISH")
	}
	if tooLong(text) {
		return CareWish{}, ErrTooLong
	}
	if authorName == "" {
		authorName = n.state.DisplayName
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now().UnixNano()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d", n.state.NodeID, text, now)))
	w := CareWish{
		ID:         hex.EncodeToString(sum[:8]),
		AuthorID:   n.state.NodeID,
		AuthorName: authorName,
		Text:       text,
		CreatedAt:  time.Now().Unix(),
		Status:     "open",
		Clock:      1,
		AuthorPub:  hex.EncodeToString(n.pub),
	}
	n.state.Wishes[w.ID] = w
	if err := n.persistLocked(); err != nil {
		delete(n.state.Wishes, w.ID) // F10: a failed write must not leave a ghost wish in memory
		return CareWish{}, fmt.Errorf("%w: %w", ErrCarePersist, err)
	}
	return w, nil
}

// OfferHelp lets an independent peer step forward with a real message of help (Stage 1 of 2).
// Does NOT mint credits yet — prevents drive-by click farming!
func (n *P2PCareNode) OfferHelp(wishID, helperID, helperName, offerMessage string) (CareWish, error) {
	if tooLong(offerMessage) {
		return CareWish{}, ErrTooLong
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.offerLocked(wishID, helperID, helperName, offerMessage)
}

func (n *P2PCareNode) offerLocked(wishID, helperID, helperName, offerMessage string) (CareWish, error) {
	w, ok := n.state.Wishes[wishID]
	if !ok {
		return CareWish{}, fmt.Errorf("ERR_WISH_NOT_FOUND:%s", wishID)
	}
	if helperID == "" {
		helperID = "helper-" + helperName
	}
	if helperID == w.AuthorID {
		return CareWish{}, fmt.Errorf("ERR_SELF_FULFILL_FORBIDDEN")
	}
	if w.Status == "confirmed" {
		return w, nil
	}
	if w.OtherOffers != "" {
		return CareWish{}, ErrCareOfferChoice
	}
	prev := w
	w.Status = "offered"
	w.OfferBy = helperID
	w.OfferName = helperName
	w.OfferMessage = offerMessage
	w.Clock++
	n.state.Wishes[wishID] = w
	if err := n.persistLocked(); err != nil {
		n.state.Wishes[wishID] = prev
		return CareWish{}, fmt.Errorf("%w: %w", ErrCarePersist, err)
	}
	return w, nil
}

// ConfirmCareReceived (Stage 2 of 2) allows ONLY the original wish-maker to confirm real help
// was received, finalizing the Ed25519 care receipt and circulating Timebank Credits!
func (n *P2PCareNode) ConfirmCareReceived(wishID, confirmerID, gratitudeNote string) (CareWish, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.confirmLocked(wishID, confirmerID, gratitudeNote)
}

func (n *P2PCareNode) confirmLocked(wishID, confirmerID, gratitudeNote string) (CareWish, error) {
	w, ok := n.state.Wishes[wishID]
	if !ok {
		return CareWish{}, fmt.Errorf("ERR_WISH_NOT_FOUND:%s", wishID)
	}
	if confirmerID != w.AuthorID || n.state.NodeID != w.AuthorID {
		return CareWish{}, fmt.Errorf("ERR_ONLY_WISH_MAKER_MAY_CONFIRM")
	}
	if w.OfferBy == "" {
		return CareWish{}, fmt.Errorf("ERR_NO_OFFER_TO_CONFIRM")
	}
	if w.Status == "confirmed" {
		return w, nil
	}
	if w.OtherOffers != "" {
		return CareWish{}, ErrCareOfferChoice
	}
	prev, prevLove := w, n.state.LoveIndex
	prevCredit, hadCredit := n.state.TimebankCredits[w.OfferBy]
	sig := ed25519.Sign(n.priv, careConfirmMsgV2(w.ID, w.OfferBy, w.OfferName, gratitudeNote))
	w.Status = "confirmed"
	w.FulfilledBy = w.OfferBy
	w.HelperName = w.OfferName
	w.GratitudeNote = gratitudeNote
	w.ReceiptID = hex.EncodeToString(sig[:8])
	w.ReceiptSig = hex.EncodeToString(sig)
	w.AuthorPub = hex.EncodeToString(n.pub)
	w.Clock++
	n.state.Wishes[wishID] = w
	// Credits and the love index only follow real mutual aid, keyed by the helper's node id
	// (not a display name anyone can reuse). A same-machine proxy helper is confirmed but not counted.
	reward, real := 1.0+w.TimebankStake, RealHelp(w)
	if real {
		n.state.TimebankCredits[w.OfferBy] += reward
		n.state.LoveIndex += 0.68
	}
	if err := n.persistLocked(); err != nil {
		n.state.Wishes[wishID] = prev
		if real {
			if hadCredit {
				n.state.TimebankCredits[w.OfferBy] = prevCredit
			} else {
				delete(n.state.TimebankCredits, w.OfferBy)
			}
		}
		n.state.LoveIndex = prevLove
		return CareWish{}, fmt.Errorf("%w: %w", ErrCarePersist, err)
	}
	return w, nil
}

// FulfillWish is a convenience single-step wrapper for trusted direct co-signed fulfillment.
func (n *P2PCareNode) FulfillWish(wishID, helperID, helperName string) (CareWish, error) {
	w, err := n.OfferHelp(wishID, helperID, helperName, "direct mutual aid")
	if err != nil {
		return CareWish{}, err
	}
	return n.ConfirmCareReceived(wishID, w.AuthorID, "thank you")
}

// Snapshot returns a clean sorted view of the node's live state.
func (n *P2PCareNode) Snapshot() (CareNodeState, []CareWish) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	list := make([]CareWish, 0, len(n.state.Wishes))
	for _, w := range n.state.Wishes {
		list = append(list, w)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt > list[j].CreatedAt })
	cp := CareNodeState{
		NodeID:          n.state.NodeID,
		DisplayName:     n.state.DisplayName,
		Wishes:          make(map[string]CareWish, len(n.state.Wishes)),
		TimebankCredits: make(map[string]float64, len(n.state.TimebankCredits)),
		LoveIndex:       n.state.LoveIndex,
		SyncedPeers:     n.state.SyncedPeers,
	}
	for k, v := range n.state.Wishes {
		cp.Wishes[k] = n.signedForExport(v)
	}
	for k, v := range n.state.TimebankCredits {
		cp.TimebankCredits[k] = v
	}
	return cp, list
}

// SyncHandler exposes the P2P CRDT sync endpoint (`POST /p2p/sync`) on any HTTP/TCP server.
func (n *P2PCareNode) SyncHandler(w http.ResponseWriter, r *http.Request) {
	var remote CareNodeState
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&remote); err != nil {
		http.Error(w, "bad sync payload", http.StatusBadRequest)
		return
	}
	_, rejected, err := n.MergeRemoteStateErr(remote)
	if err != nil {
		http.Error(w, "sync persist failed", http.StatusInternalServerError)
		return
	}
	localSnap := n.syncSnapshot()
	w.Header().Set("Content-Type", "application/json")
	if rejected > 0 {
		w.Header().Set("X-Sync-Rejected", strconv.Itoa(rejected))
	}
	_ = json.NewEncoder(w).Encode(localSnap)
}

// SyncWithPeer performs a real bidirectional HTTP/TCP CRDT sync with a remote peer node URL.
func (n *P2PCareNode) SyncWithPeer(peerBaseURL string) (int, error) {
	// 先走差量同步（单个请求 ≤ 1 MiB）；对端是老版本（没有这些路径）时退回下面的整份同步。
	changed, err := n.syncDelta(peerBaseURL, newSyncClient())
	if !errors.Is(err, ErrDeltaUnsupported) {
		if err == nil {
			n.mu.Lock()
			n.state.SyncedPeers++
			n.mu.Unlock()
		}
		return changed, err
	}
	return n.syncWithPeerFull(peerBaseURL)
}

// syncWithPeerFull 是老的整份同步（POST /p2p/sync，4 MiB 上限）。
func (n *P2PCareNode) syncWithPeerFull(peerBaseURL string) (int, error) {
	localSnap := n.syncSnapshot()
	body, _ := json.Marshal(localSnap)
	// A redirect must never forward the snapshot beyond the approved peer.
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Post(peerBaseURL+"/p2p/sync", "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("peer sync: HTTP %d", resp.StatusCode)
	}
	var remoteSnap CareNodeState
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&remoteSnap); err != nil {
		return 0, err
	}
	changed, _, err := n.MergeRemoteStateErr(remoteSnap)
	if err != nil {
		return 0, err
	}
	n.mu.Lock()
	n.state.SyncedPeers++
	n.mu.Unlock()
	return changed, nil
}

// ExportPocketXYZ exports this sovereign node's wishes & timebank credits into a portable .xyz v2.0 capsule.
func (n *P2PCareNode) ExportPocketXYZ(outPath string) (PortableCapsule, error) {
	snap, _ := n.Snapshot()
	raw, _ := json.MarshalIndent(snap, "", "  ")
	store := NewContentBlobStore()
	layer := NewBaseCoWLayer("sovereign-pocket", store)
	layer.Author = snap.DisplayName
	layer.Write("pocket/care_state.json", raw)
	return ExportCoWToCapsule(outPath, []*CoWLayer{layer}, store)
}
