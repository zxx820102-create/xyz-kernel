package kernel

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"unicode/utf8"
)

// EncryptedMessage is one end-to-end encrypted message (for either a 1-on-1 DM or a Group Circle).
// Ciphertext NEVER exposes plaintext to relays or servers; Retracted tombstones allow genuine forgetting!
type EncryptedMessage struct {
	ID            string `json:"id"`
	ChannelID     string `json:"channel_id"` // "dm:..." or "group:..."
	SenderID      string `json:"sender_id"`
	Epoch         uint64 `json:"epoch"`      // key-rotation epoch (advances whenever a group member leaves!)
	Nonce         []byte `json:"nonce"`      // 12-byte random AES-GCM nonce
	Ciphertext    []byte `json:"ciphertext"` // AES-256-GCM sealed bytes (wiped to nil on retraction/burn!)
	BurnAfterRead bool   `json:"burn_after_read,omitempty"`
	ExpiresAtUnix int64  `json:"expires_at_unix,omitempty"` // 0 = no expiry; >0 = auto-burn after TTL (e.g. 1 month)
	Retracted     bool   `json:"retracted"`
}

// DirectChannel establishes a 1-on-1 forward-secret DM session between two people using X25519 PFS.
type DirectChannel struct {
	ChannelID string
	PeerA     string
	PeerB     string
	aead      *FastAEAD
	Messages  []*EncryptedMessage
}

// NewDirectChannel negotiates a fresh ephemeral X25519 shared secret between PeerA and PeerB.
func NewDirectChannel(peerA, peerB string) (*DirectChannel, error) {
	hsA, err := NewEphemeralHandshake()
	if err != nil {
		return nil, err
	}
	hsB, err := NewEphemeralHandshake()
	if err != nil {
		return nil, err
	}
	sessKey, err := hsA.DeriveForwardSecretKey(hsB.Pub, nil)
	if err != nil {
		return nil, err
	}
	aead, err := NewFastAEAD(sessKey)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte("dm|" + peerA + "|" + peerB))
	return &DirectChannel{
		ChannelID: "dm:" + hex.EncodeToString(sum[:6]),
		PeerA:     peerA,
		PeerB:     peerB,
		aead:      aead,
	}, nil
}

// Send seals a private 1-on-1 message with AES-256-GCM + channel AAD binding.
func (d *DirectChannel) Send(senderID string, plaintext []byte) (*EncryptedMessage, error) {
	if utf8.RuneCount(plaintext) > MaxTextRunes {
		return nil, ErrTooLong
	}
	if senderID != d.PeerA && senderID != d.PeerB {
		return nil, fmt.Errorf("ERR_DM_UNAUTHORIZED_SENDER:%s", senderID)
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	aad := []byte(d.ChannelID + "|" + senderID)
	ct := d.aead.SealInto(nil, nonce, plaintext, aad)
	idSum := sha256.Sum256(append(nonce, ct...))
	msg := &EncryptedMessage{
		ID:         hex.EncodeToString(idSum[:8]),
		ChannelID:  d.ChannelID,
		SenderID:   senderID,
		Epoch:      1,
		Nonce:      nonce,
		Ciphertext: ct,
	}
	d.Messages = append(d.Messages, msg)
	return msg, nil
}

// SendEphemeral seals a 1-on-1 message with Burn-After-Read and/or TTL auto-incineration
// (e.g., 1-hour secret or 30-day "月后即焚" ephemeral note).
func (d *DirectChannel) SendEphemeral(senderID string, plaintext []byte, burnAfterRead bool, expiresAtUnix int64) (*EncryptedMessage, error) {
	msg, err := d.Send(senderID, plaintext)
	if err != nil {
		return nil, err
	}
	msg.BurnAfterRead = burnAfterRead
	msg.ExpiresAtUnix = expiresAtUnix
	return msg, nil
}

// ReadAt decrypts a 1-on-1 message at `nowUnix`:
//   - If expired (`ExpiresAtUnix > 0 && nowUnix > ExpiresAtUnix`), cryptographically wipes & rejects!
//   - If `BurnAfterRead`, returns plaintext ONCE and immediately zeroes ciphertext forever!
func (d *DirectChannel) ReadAt(msg *EncryptedMessage, nowUnix int64) ([]byte, error) {
	if msg == nil || msg.Retracted || len(msg.Ciphertext) == 0 {
		return nil, fmt.Errorf("ERR_MSG_RETRACTED_OR_EMPTY")
	}
	if msg.ExpiresAtUnix > 0 && nowUnix > msg.ExpiresAtUnix {
		wipeMessage(msg)
		return nil, fmt.Errorf("ERR_MSG_EXPIRED_AND_BURNED")
	}
	aad := []byte(d.ChannelID + "|" + msg.SenderID)
	plain, err := d.aead.OpenInto(nil, msg.Nonce, msg.Ciphertext, aad)
	if err != nil {
		return nil, err
	}
	if msg.BurnAfterRead {
		wipeMessage(msg)
	}
	return plain, nil
}

func wipeMessage(m *EncryptedMessage) {
	for i := range m.Ciphertext {
		m.Ciphertext[i] = 0
	}
	m.Ciphertext = nil
	m.Retracted = true
}

// RetractMessage cryptographically wipes the ciphertext so a retracted message is truly forgotten.
func (d *DirectChannel) RetractMessage(msgID, requesterID string) error {
	for _, m := range d.Messages {
		if m.ID == msgID {
			if m.SenderID != requesterID {
				return fmt.Errorf("ERR_ONLY_SENDER_MAY_RETRACT")
			}
			for i := range m.Ciphertext {
				m.Ciphertext[i] = 0
			}
			m.Ciphertext = nil
			m.Retracted = true
			return nil
		}
	}
	return fmt.Errorf("ERR_MSG_NOT_FOUND:%s", msgID)
}

// GroupCircle is an encrypted community/family/project chat room with automatic Epoch Key Rotation
// whenever a member leaves (forward secrecy: departed members CANNOT decrypt future messages!).
type GroupCircle struct {
	GroupID   string
	Name      string
	Epoch     uint64
	Members   map[string]bool
	epochKeys map[uint64]*FastAEAD
	Messages  []*EncryptedMessage
}

func NewGroupCircle(name string, initialMembers []string) (*GroupCircle, error) {
	g := &GroupCircle{
		Name:      name,
		Epoch:     1,
		Members:   make(map[string]bool, len(initialMembers)),
		epochKeys: make(map[uint64]*FastAEAD),
	}
	for _, m := range initialMembers {
		g.Members[m] = true
	}
	sum := sha256.Sum256([]byte("group|" + name))
	g.GroupID = "group:" + hex.EncodeToString(sum[:6])
	if err := g.rotateKeyLocked(); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *GroupCircle) rotateKeyLocked() error {
	var key [32]byte
	if _, err := io.ReadFull(rand.Reader, key[:]); err != nil {
		return err
	}
	aead, err := NewFastAEAD(key)
	if err != nil {
		return err
	}
	g.epochKeys[g.Epoch] = aead
	return nil
}

// LeaveMember removes a member and immediately rotates the group's epoch key (forward secrecy!).
func (g *GroupCircle) LeaveMember(memberID string) error {
	if !g.Members[memberID] {
		return fmt.Errorf("ERR_NOT_A_MEMBER:%s", memberID)
	}
	delete(g.Members, memberID)
	g.Epoch++
	return g.rotateKeyLocked()
}

// SendGroupMessage encrypts a message under the current epoch key (only active members may send).
func (g *GroupCircle) SendGroupMessage(senderID string, plaintext []byte) (*EncryptedMessage, error) {
	if !g.Members[senderID] {
		return nil, fmt.Errorf("ERR_GROUP_NOT_A_MEMBER:%s", senderID)
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	aad := []byte(fmt.Sprintf("%s|%d|%s", g.GroupID, g.Epoch, senderID))
	ct := g.epochKeys[g.Epoch].SealInto(nil, nonce, plaintext, aad)
	idSum := sha256.Sum256(append(nonce, ct...))
	msg := &EncryptedMessage{
		ID:         hex.EncodeToString(idSum[:8]),
		ChannelID:  g.GroupID,
		SenderID:   senderID,
		Epoch:      g.Epoch,
		Nonce:      nonce,
		Ciphertext: ct,
	}
	g.Messages = append(g.Messages, msg)
	return msg, nil
}

// ReadGroupMessage decrypts a group message ONLY for an active member holding that epoch's key.
func (g *GroupCircle) ReadGroupMessage(readerID string, msg *EncryptedMessage) ([]byte, error) {
	if !g.Members[readerID] {
		return nil, fmt.Errorf("ERR_GROUP_ACCESS_DENIED:%s", readerID)
	}
	aead, ok := g.epochKeys[msg.Epoch]
	if !ok || msg.Retracted {
		return nil, fmt.Errorf("ERR_GROUP_EPOCH_KEY_UNAVAILABLE")
	}
	aad := []byte(fmt.Sprintf("%s|%d|%s", g.GroupID, msg.Epoch, msg.SenderID))
	return aead.OpenInto(nil, msg.Nonce, msg.Ciphertext, aad)
}
