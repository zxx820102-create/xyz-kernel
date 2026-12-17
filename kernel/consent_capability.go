package kernel

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ConsentCapability is a self-verifying, Ed25519-signed, time-bounded, attenuating capability
// token (UCAN/Macaroon principle) giving every human mathematical sovereignty over their data,
// memory, and AI agents:
//   - Strict Attenuation: a delegated child capability can ONLY narrow scope and shorten expiry,
//     NEVER escalate privileges beyond its parent!
//   - Cascading Instant Revocation: revoking any parent token ID immediately invalidates the
//     entire subtree of derived agent capabilities fail-closed.
type ConsentCapability struct {
	TokenID      string `json:"token_id"`
	ParentID     string `json:"parent_id,omitempty"`
	IssuerPubHex string `json:"issuer_pub_hex"`
	Audience     string `json:"audience"` // human, agent, or device ID receiving consent
	Scope        string `json:"scope"`    // hierarchical scope, e.g. "memory/health/read"
	NotBefore    int64  `json:"not_before"`
	ExpiresAt    int64  `json:"expires_at"`
	SigHex       string `json:"sig_hex"`
}

func capabilityPayloadBytes(c ConsentCapability) []byte {
	raw, _ := json.Marshal(struct {
		TokenID   string `json:"token_id"`
		ParentID  string `json:"parent_id,omitempty"`
		Issuer    string `json:"issuer"`
		Audience  string `json:"audience"`
		Scope     string `json:"scope"`
		NotBefore int64  `json:"not_before"`
		ExpiresAt int64  `json:"expires_at"`
	}{c.TokenID, c.ParentID, c.IssuerPubHex, c.Audience, c.Scope, c.NotBefore, c.ExpiresAt})
	return raw
}

// IssueRootConsent creates a human-signed root capability token.
func IssueRootConsent(issuerPriv ed25519.PrivateKey, audience, scope string, notBefore, expiresAt time.Time) (ConsentCapability, error) {
	if audience == "" || scope == "" || !expiresAt.After(notBefore) {
		return ConsentCapability{}, fmt.Errorf("ERR_INVALID_CONSENT_ARGS")
	}
	pubHex := hex.EncodeToString(issuerPriv.Public().(ed25519.PublicKey))
	c := ConsentCapability{
		IssuerPubHex: pubHex,
		Audience:     audience,
		Scope:        scope,
		NotBefore:    notBefore.Unix(),
		ExpiresAt:    expiresAt.Unix(),
	}
	idSum := sha256.Sum256(capabilityPayloadBytes(c))
	c.TokenID = hex.EncodeToString(idSum[:12])
	sig := ed25519.Sign(issuerPriv, capabilityPayloadBytes(c))
	c.SigHex = hex.EncodeToString(sig)
	return c, nil
}

// ScopeIsAttenuation returns true iff childScope is identical to or strictly narrower than parentScope
// (e.g. parent="memory/health" -> child="memory/health/read" is allowed; "memory/finance" is REJECTED!).
func ScopeIsAttenuation(parentScope, childScope string) bool {
	if childScope == parentScope {
		return true
	}
	return strings.HasPrefix(childScope, parentScope+"/")
}

// DelegateConsent creates a strictly attenuated child capability signed by the delegator.
func DelegateConsent(parent ConsentCapability, delegatorPriv ed25519.PrivateKey, childAudience, childScope string, childExpires time.Time) (ConsentCapability, error) {
	if !ScopeIsAttenuation(parent.Scope, childScope) {
		return ConsentCapability{}, fmt.Errorf("ERR_SCOPE_ESCALATION_FORBIDDEN:%s->%s", parent.Scope, childScope)
	}
	if childExpires.Unix() > parent.ExpiresAt {
		return ConsentCapability{}, fmt.Errorf("ERR_EXPIRY_ESCALATION_FORBIDDEN")
	}
	pubHex := hex.EncodeToString(delegatorPriv.Public().(ed25519.PublicKey))
	c := ConsentCapability{
		ParentID:     parent.TokenID,
		IssuerPubHex: pubHex,
		Audience:     childAudience,
		Scope:        childScope,
		NotBefore:    parent.NotBefore,
		ExpiresAt:    childExpires.Unix(),
	}
	idSum := sha256.Sum256(capabilityPayloadBytes(c))
	c.TokenID = hex.EncodeToString(idSum[:12])
	sig := ed25519.Sign(delegatorPriv, capabilityPayloadBytes(c))
	c.SigHex = hex.EncodeToString(sig)
	return c, nil
}

// VerifyConsentChain verifies an entire root->...->leaf delegation chain fail-closed:
//   - Every link has a valid Ed25519 signature
//   - Every link is within [NotBefore, ExpiresAt] at `now`
//   - Every child strictly attenuates its parent's scope and expiry
//   - NO token ID in the entire chain appears in `revokedIDs` (cascading revocation!)
//
// WARNING: this function does NOT pin the root and does NOT check that each link was issued by
// the previous link's audience. Anyone can mint a self-signed root, or splice their own signed
// link under someone else's root, and still get nil. It must NOT be used as the basis for an
// authorization decision. Use VerifyConsentChainFrom, which takes the trusted root key.
func VerifyConsentChain(chain []ConsentCapability, requiredScope string, now time.Time, revokedIDs map[string]bool) error {
	if len(chain) == 0 {
		return fmt.Errorf("ERR_EMPTY_CONSENT_CHAIN")
	}
	nowUnix := now.Unix()
	for i, c := range chain {
		if revokedIDs[c.TokenID] {
			return fmt.Errorf("ERR_CONSENT_REVOKED:%s", c.TokenID)
		}
		if nowUnix < c.NotBefore || nowUnix > c.ExpiresAt {
			return fmt.Errorf("ERR_CONSENT_EXPIRED_OR_NOT_YET_VALID:%s", c.TokenID)
		}
		pub, err := hex.DecodeString(c.IssuerPubHex)
		if err != nil || len(pub) != ed25519.PublicKeySize {
			return fmt.Errorf("ERR_BAD_ISSUER_KEY")
		}
		sig, err := hex.DecodeString(c.SigHex)
		if err != nil || len(sig) != ed25519.SignatureSize {
			return fmt.Errorf("ERR_BAD_SIG")
		}
		if !ed25519.Verify(ed25519.PublicKey(pub), capabilityPayloadBytes(c), sig) {
			return fmt.Errorf("ERR_CONSENT_SIG_INVALID:%s", c.TokenID)
		}
		if i > 0 {
			prev := chain[i-1]
			if c.ParentID != prev.TokenID {
				return fmt.Errorf("ERR_CONSENT_CHAIN_BREAK")
			}
			if !ScopeIsAttenuation(prev.Scope, c.Scope) {
				return fmt.Errorf("ERR_CONSENT_ESCALATION_DETECTED")
			}
			if c.ExpiresAt > prev.ExpiresAt {
				return fmt.Errorf("ERR_CONSENT_EXPIRY_ESCALATION")
			}
		}
	}
	leaf := chain[len(chain)-1]
	if !ScopeIsAttenuation(leaf.Scope, requiredScope) {
		return fmt.Errorf("ERR_CONSENT_INSUFFICIENT_SCOPE: have=%s need=%s", leaf.Scope, requiredScope)
	}
	return nil
}

// ErrAudienceNotKey is returned by VerifyConsentChainFrom when a link's Audience is not a
// 64-character hex-encoded Ed25519 public key (so it cannot be matched to the next issuer).
var ErrAudienceNotKey = errors.New("ERR_AUDIENCE_NOT_KEY")

func audienceKey(aud string) (ed25519.PublicKey, error) {
	if len(aud) != 2*ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: %q", ErrAudienceNotKey, aud)
	}
	b, err := hex.DecodeString(aud)
	if err != nil {
		return nil, fmt.Errorf("%w: %q", ErrAudienceNotKey, aud)
	}
	return ed25519.PublicKey(b), nil
}

// VerifyConsentChainFrom verifies the chain like VerifyConsentChain AND pins who it hangs from:
//   - the root link's Issuer must equal trustedRoot (a self-signed root of a stranger is rejected);
//   - every link's Audience must be a 64-hex Ed25519 public key (else ErrAudienceNotKey);
//   - every child's IssuerPubHex must equal its parent's Audience (a stranger's signature
//     spliced under someone else's root is rejected).
//
// Which key is the trusted root (the person, a device, one per family member) is a decision for
// the owner; this function only enforces whatever key the caller passes in.
func VerifyConsentChainFrom(chain []ConsentCapability, trustedRoot ed25519.PublicKey, requiredScope string, now time.Time, revokedIDs map[string]bool) error {
	if len(chain) == 0 {
		return fmt.Errorf("ERR_EMPTY_CONSENT_CHAIN")
	}
	if len(trustedRoot) != ed25519.PublicKeySize {
		return fmt.Errorf("ERR_BAD_TRUSTED_ROOT")
	}
	rootIssuer, err := hex.DecodeString(chain[0].IssuerPubHex)
	if err != nil || !bytes.Equal(rootIssuer, trustedRoot) {
		return fmt.Errorf("ERR_CONSENT_UNTRUSTED_ROOT")
	}
	for i, c := range chain {
		aud, err := audienceKey(c.Audience)
		if err != nil {
			return err
		}
		if i+1 < len(chain) {
			next, err := hex.DecodeString(chain[i+1].IssuerPubHex)
			if err != nil || !bytes.Equal(next, aud) {
				return fmt.Errorf("ERR_CONSENT_ISSUER_NOT_AUDIENCE:%s", chain[i+1].TokenID)
			}
		}
	}
	return VerifyConsentChain(chain, requiredScope, now, revokedIDs)
}
