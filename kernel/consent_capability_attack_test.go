package kernel

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

// TT-10: attacker-view negative tests for the consent chain. "Who may read whose memory"
// is decided here, so every row below is an attack that MUST be rejected.

type attackKeys struct {
	alicePub, agentPub, bobPub, mallPub     ed25519.PublicKey
	alicePriv, agentPriv, bobPriv, mallPriv ed25519.PrivateKey
}

func newAttackKeys(t *testing.T) attackKeys {
	t.Helper()
	var k attackKeys
	var err error
	if k.alicePub, k.alicePriv, err = ed25519.GenerateKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	if k.agentPub, k.agentPriv, err = ed25519.GenerateKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	if k.bobPub, k.bobPriv, err = ed25519.GenerateKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	if k.mallPub, k.mallPriv, err = ed25519.GenerateKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	return k
}

func pubHex(p ed25519.PublicKey) string { return hex.EncodeToString(p) }

// forgeLink signs a link with arbitrary fields (what an attacker holding a private key can do
// without going through DelegateConsent's guards).
func forgeLink(t *testing.T, priv ed25519.PrivateKey, parentID, audience, scope string, nb, exp int64) ConsentCapability {
	t.Helper()
	c := ConsentCapability{
		ParentID:     parentID,
		IssuerPubHex: pubHex(priv.Public().(ed25519.PublicKey)),
		Audience:     audience,
		Scope:        scope,
		NotBefore:    nb,
		ExpiresAt:    exp,
	}
	idSum := sha256.Sum256(capabilityPayloadBytes(c))
	c.TokenID = hex.EncodeToString(idSum[:12])
	c.SigHex = hex.EncodeToString(ed25519.Sign(priv, capabilityPayloadBytes(c)))
	return c
}

type attackRow struct {
	name      string
	needsRoot bool // only a root-pinned verifier can reject this row
	scope     string
	revoke    func(chain []ConsentCapability) map[string]bool
	wantErr   string // substring of the expected error
	build     func(t *testing.T, k attackKeys, now time.Time) (chain []ConsentCapability, trusted ed25519.PublicKey)
}

func attackRows() []attackRow {
	mustRoot := func(t *testing.T, priv ed25519.PrivateKey, aud, scope string, nb, exp time.Time) ConsentCapability {
		t.Helper()
		c, err := IssueRootConsent(priv, aud, scope, nb, exp)
		if err != nil {
			t.Fatalf("issue root: %v", err)
		}
		return c
	}
	return []attackRow{
		{
			name: "1-stranger-signature-spliced-under-alices-root", needsRoot: true,
			scope: "memory/health/read", wantErr: "ERR_CONSENT_ISSUER_NOT_AUDIENCE",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				// mallory was never given anything by alice, but can sign a child pointing at alice's root id
				child, err := DelegateConsent(root, k.mallPriv, pubHex(k.mallPub), "memory/health/read", now.Add(time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				return []ConsentCapability{root, child}, k.alicePub
			},
		},
		{
			name: "1b-stranger-signs-the-middle-link-of-a-three-link-chain", needsRoot: true,
			scope: "memory/health/read", wantErr: "ERR_CONSENT_ISSUER_NOT_AUDIENCE",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				// alice -> agent; mallory (not the audience) signs the middle link naming eve;
				// eve then signs a perfectly legitimate last link. Only the middle hop is forged.
				evePub, evePriv, err := ed25519.GenerateKey(rand.Reader)
				if err != nil {
					t.Fatal(err)
				}
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				mid, err := DelegateConsent(root, k.mallPriv, pubHex(evePub), "memory/health/read", now.Add(30*time.Minute))
				if err != nil {
					t.Fatal(err)
				}
				leaf, err := DelegateConsent(mid, evePriv, pubHex(k.mallPub), "memory/health/read", now.Add(10*time.Minute))
				if err != nil {
					t.Fatal(err)
				}
				return []ConsentCapability{root, mid, leaf}, k.alicePub
			},
		},
		{
			// TESTGAP (kills mutation Y3: the next link's issuer may also be "the trusted root itself";
			// Y1, first hop only, is already killed by zz_vfy_last_splice_test.go).
			// The root key gets no exemption: alice made agent the audience, so a child signed by
			// alice's key instead of agent's is not a hop agent authorised.
			name: "1c-trusted-root-key-signs-a-link-it-is-not-the-audience-of", needsRoot: true,
			scope: "memory/health/read", wantErr: "ERR_CONSENT_ISSUER_NOT_AUDIENCE",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				child, err := DelegateConsent(root, k.alicePriv, pubHex(k.bobPub), "memory/health/read", now.Add(time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				return []ConsentCapability{root, child}, k.alicePub
			},
		},
		{
			name: "2-self-signed-root-claiming-all-memory", needsRoot: true,
			scope: "memory/health/read", wantErr: "ERR_CONSENT_UNTRUSTED_ROOT",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.mallPriv, pubHex(k.mallPub), "memory", now.Add(-time.Minute), now.Add(24*time.Hour))
				return []ConsentCapability{root}, k.alicePub
			},
		},
		{
			name:  "3-scope-memory/health-escalated-to-memory/healthcare",
			scope: "memory/healthcare", wantErr: "ERR_CONSENT_ESCALATION_DETECTED",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				child := forgeLink(t, k.agentPriv, root.TokenID, pubHex(k.bobPub), "memory/healthcare", root.NotBefore, now.Add(time.Hour).Unix())
				return []ConsentCapability{root, child}, k.alicePub
			},
		},
		{
			name:  "3b-leaf-memory/health-asked-for-memory/healthcare",
			scope: "memory/healthcare", wantErr: "ERR_CONSENT_INSUFFICIENT_SCOPE",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				return []ConsentCapability{root}, k.alicePub
			},
		},
		{
			name:  "4-not-before-in-the-future",
			scope: "memory/health", wantErr: "ERR_CONSENT_EXPIRED_OR_NOT_YET_VALID",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(time.Hour), now.Add(24*time.Hour))
				return []ConsentCapability{root}, k.alicePub
			},
		},
		{
			name:  "5-child-expires-after-parent",
			scope: "memory/health/read", wantErr: "ERR_CONSENT_EXPIRY_ESCALATION",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(time.Hour))
				child := forgeLink(t, k.agentPriv, root.TokenID, pubHex(k.bobPub), "memory/health/read", root.NotBefore, now.Add(48*time.Hour).Unix())
				return []ConsentCapability{root, child}, k.alicePub
			},
		},
		{
			name:  "6-parent-id-chain-break",
			scope: "memory/health/read", wantErr: "ERR_CONSENT_CHAIN_BREAK",
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				child := forgeLink(t, k.agentPriv, "deadbeefdeadbeefdeadbeef", pubHex(k.bobPub), "memory/health/read", root.NotBefore, now.Add(time.Hour).Unix())
				return []ConsentCapability{root, child}, k.alicePub
			},
		},
		{
			name:  "7-revoke-the-middle-link",
			scope: "memory/health/read/x", wantErr: "ERR_CONSENT_REVOKED",
			revoke: func(c []ConsentCapability) map[string]bool { return map[string]bool{c[1].TokenID: true} },
			build: func(t *testing.T, k attackKeys, now time.Time) ([]ConsentCapability, ed25519.PublicKey) {
				root := mustRoot(t, k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
				mid, err := DelegateConsent(root, k.agentPriv, pubHex(k.bobPub), "memory/health/read", now.Add(2*time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				leaf, err := DelegateConsent(mid, k.bobPriv, pubHex(k.mallPub), "memory/health/read/x", now.Add(time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				return []ConsentCapability{root, mid, leaf}, k.alicePub
			},
		},
	}
}

func TestConsentChainAttackerView(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 5, 0, 0, time.UTC)
	k := newAttackKeys(t)
	for _, row := range attackRows() {
		row := row
		t.Run(row.name, func(t *testing.T) {
			chain, trusted := row.build(t, k, now)
			var revoked map[string]bool
			if row.revoke != nil {
				revoked = row.revoke(chain)
			}
			for _, v := range attackVerifiers() {
				if row.needsRoot && !v.pinsRoot {
					continue // the legacy verifier cannot reject these by design; see its WARNING
				}
				err := v.fn(chain, trusted, row.scope, now, revoked)
				if err == nil {
					t.Fatalf("%s: ATTACK ACCEPTED (want error containing %q)", v.name, row.wantErr)
				}
				if !strings.Contains(err.Error(), row.wantErr) {
					t.Fatalf("%s: rejected for the wrong reason: got %q want %q", v.name, err, row.wantErr)
				}
			}
		})
	}
}

type attackVerifier struct {
	name     string
	pinsRoot bool
	fn       func(chain []ConsentCapability, trusted ed25519.PublicKey, scope string, now time.Time, revoked map[string]bool) error
}

func attackVerifiers() []attackVerifier {
	return []attackVerifier{{
		name: "VerifyConsentChain",
		fn: func(chain []ConsentCapability, _ ed25519.PublicKey, scope string, now time.Time, revoked map[string]bool) error {
			return VerifyConsentChain(chain, scope, now, revoked)
		},
	}, {
		name:     "VerifyConsentChainFrom",
		pinsRoot: true,
		fn: func(chain []ConsentCapability, trusted ed25519.PublicKey, scope string, now time.Time, revoked map[string]bool) error {
			return VerifyConsentChainFrom(chain, trusted, scope, now, revoked)
		},
	}}
}

// Audience that is not a 64-hex key is refused by the pinned entry point.
func TestVerifyConsentChainFromAudienceNotKey(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 5, 0, 0, time.UTC)
	k := newAttackKeys(t)
	for _, aud := range []string{"agent-A", "", strings.Repeat("z", 64), pubHex(k.agentPub)[:62]} {
		root, err := IssueRootConsent(k.alicePriv, aud, "memory/health", now.Add(-time.Minute), now.Add(time.Hour))
		if err != nil {
			continue // IssueRootConsent already refuses the empty audience
		}
		err = VerifyConsentChainFrom([]ConsentCapability{root}, k.alicePub, "memory/health", now, nil)
		if !errors.Is(err, ErrAudienceNotKey) {
			t.Fatalf("audience %q: want ErrAudienceNotKey, got %v", aud, err)
		}
	}
	if err := VerifyConsentChainFrom(nil, k.alicePub, "x", now, nil); err == nil {
		t.Fatal("empty chain accepted")
	}
	root, _ := IssueRootConsent(k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(time.Hour))
	if err := VerifyConsentChainFrom([]ConsentCapability{root}, nil, "memory/health", now, nil); err == nil {
		t.Fatal("nil trusted root accepted")
	}
}

// Positive control: the same builders' honest chain is accepted, so the rows above fail
// for the stated reason and not because everything is rejected.
func TestConsentChainHonestControl(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 5, 0, 0, time.UTC)
	k := newAttackKeys(t)
	root, err := IssueRootConsent(k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	child, err := DelegateConsent(root, k.agentPriv, pubHex(k.bobPub), "memory/health/read", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range attackVerifiers() {
		if err := v.fn([]ConsentCapability{root, child}, k.alicePub, "memory/health/read", now, nil); err != nil {
			t.Fatalf("%s: honest chain rejected: %v", v.name, err)
		}
	}
}

// Unit pin for the scope boundary (mutation M3: HasPrefix without the "/" boundary).
func TestScopeIsAttenuationBoundary(t *testing.T) {
	cases := []struct {
		parent, child string
		want          bool
	}{
		{"memory/health", "memory/health", true},
		{"memory/health", "memory/health/read", true},
		{"memory/health", "memory/healthcare", false},
		{"memory/health", "memory/health2", false},
		{"memory/health", "memory", false},
		{"memory/health", "memory/finance", false},
		{"memory/health", "memory/health/", true}, // trailing slash is still under the parent
	}
	for _, c := range cases {
		if got := ScopeIsAttenuation(c.parent, c.child); got != c.want {
			t.Errorf("ScopeIsAttenuation(%q,%q)=%v want %v", c.parent, c.child, got, c.want)
		}
	}
}
