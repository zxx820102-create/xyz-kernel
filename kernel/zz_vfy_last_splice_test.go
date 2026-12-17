package kernel

import (
	"strings"
	"testing"
	"time"
)

// 非作者红队补的镜像行（Y1：只核第一跳）：三环链最后一跳被陌生人拼接。
// alice -> agent（根），agent -> bob（合法中间环），mallory 冒签最后一环（签发者应是 bob）。
func TestVfyLastHopSplice(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 5, 0, 0, time.UTC)
	k := newAttackKeys(t)
	root, err := IssueRootConsent(k.alicePriv, pubHex(k.agentPub), "memory/health", now.Add(-time.Minute), now.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	mid, err := DelegateConsent(root, k.agentPriv, pubHex(k.bobPub), "memory/health/read", now.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := DelegateConsent(mid, k.mallPriv, pubHex(k.mallPub), "memory/health/read", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	err = VerifyConsentChainFrom([]ConsentCapability{root, mid, leaf}, k.alicePub, "memory/health/read", now, nil)
	if err == nil || !strings.Contains(err.Error(), "ERR_CONSENT_ISSUER_NOT_AUDIENCE") {
		t.Fatalf("last-hop splice: want ERR_CONSENT_ISSUER_NOT_AUDIENCE, got %v", err)
	}
}
