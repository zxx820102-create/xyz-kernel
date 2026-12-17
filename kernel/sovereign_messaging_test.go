package kernel

import (
	"bytes"
	"testing"
)

func TestSovereignMessagingE2EEDMRetractionAndGroupEpochKeyRotation(t *testing.T) {
	// 1. 1-on-1 Forward-Secret DM (X25519 PFS + AES-256-GCM)
	dm, err := NewDirectChannel("alice", "bob")
	if err != nil {
		t.Fatalf("NewDirectChannel: %v", err)
	}
	// Outsider cannot send!
	if _, err := dm.Send("eve", []byte("intrusion")); err == nil {
		t.Fatalf("expected ERR_DM_UNAUTHORIZED_SENDER")
	}
	secret := []byte("Hey Bob, thank you for helping my mom today!")
	msg, err := dm.Send("alice", secret)
	if err != nil {
		t.Fatalf("dm.Send: %v", err)
	}
	// Ciphertext MUST NOT contain plaintext!
	if bytes.Contains(msg.Ciphertext, []byte("thank you")) {
		t.Fatalf("plaintext leaked in DM ciphertext!")
	}
	plain, err := dm.Read(msg)
	if err != nil || string(plain) != string(secret) {
		t.Fatalf("dm.Read mismatch: plain=%q err=%v", string(plain), err)
	}
	// Cryptographic retraction wipes ciphertext forever (only sender may retract!)
	if err := dm.RetractMessage(msg.ID, "bob"); err == nil {
		t.Fatalf("expected ERR_ONLY_SENDER_MAY_RETRACT")
	}
	if err := dm.RetractMessage(msg.ID, "alice"); err != nil {
		t.Fatalf("RetractMessage: %v", err)
	}
	if _, err := dm.Read(msg); err == nil {
		t.Fatalf("expected retracted DM to fail-closed")
	}

	// 2. Encrypted Group Circle with Forward-Secret Epoch Key Rotation on Member Leave
	grp, err := NewGroupCircle("Neighborhood Healing Circle", []string{"alice", "bob", "carol"})
	if err != nil {
		t.Fatalf("NewGroupCircle: %v", err)
	}
	m1, err := grp.SendGroupMessage("alice", []byte("Welcome everyone!"))
	if err != nil || m1.Epoch != 1 {
		t.Fatalf("SendGroupMessage epoch 1 failed: err=%v", err)
	}
	got1, err := grp.ReadGroupMessage("carol", m1)
	if err != nil || string(got1) != "Welcome everyone!" {
		t.Fatalf("carol ReadGroupMessage failed: %q err=%v", string(got1), err)
	}

	// Carol leaves -> group rotates key to Epoch 2 -> Carol CANNOT send or read Epoch 2 messages!
	if err := grp.LeaveMember("carol"); err != nil {
		t.Fatalf("LeaveMember: %v", err)
	}
	if _, err := grp.SendGroupMessage("carol", []byte("after leaving")); err == nil {
		t.Fatalf("expected departed member to be blocked from sending")
	}
	m2, err := grp.SendGroupMessage("bob", []byte("Epoch 2 private family update"))
	if err != nil || m2.Epoch != 2 {
		t.Fatalf("SendGroupMessage epoch 2 failed: err=%v epoch=%d", err, m2.Epoch)
	}
	if _, err := grp.ReadGroupMessage("carol", m2); err == nil {
		t.Fatalf("expected departed member carol to be blocked from reading epoch 2 message")
	}
	got2, err := grp.ReadGroupMessage("alice", m2)
	if err != nil || string(got2) != "Epoch 2 private family update" {
		t.Fatalf("alice ReadGroupMessage epoch 2 failed: %q err=%v", string(got2), err)
	}

	t.Logf("SOVEREIGN MESSAGING: 1-on-1 X25519 PFS DM + Retraction=PASS | Group Circle Epoch 1->2 Key Rotation (departed blocked)=PASS")
}
