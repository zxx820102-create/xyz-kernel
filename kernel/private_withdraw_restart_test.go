package kernel

import "testing"

func TestPrivateWishWithdrawWorksAfterRestartWithoutEnteringPublicIndex(t *testing.T) {
	dir := t.TempDir()
	var key [32]byte
	for i := range key {
		key[i] = byte(0x42 + i)
	}

	sea, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatalf("open 1: %v", err)
	}
	w, err := sea.PostWishDurable("alice", "quiet", "my private wish", false)
	if err != nil {
		t.Fatalf("publish private: %v", err)
	}
	if err := sea.Close(); err != nil {
		t.Fatalf("close 1: %v", err)
	}

	// Reopen: private wish must NOT appear in public list, must reject non-owner withdraw,
	// and must allow the true owner to withdraw durably.
	sea2, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatalf("open 2: %v", err)
	}
	if got := sea2.PublicWishes(); len(got) != 0 {
		t.Fatalf("private wish leaked into public list: %+v", got)
	}
	if _, err := sea2.ReadPrivateWish(w.ID); err != nil {
		t.Fatalf("owner should still read private wish after restart: %v", err)
	}
	if err := sea2.WithdrawWishDurable(w.ID, "bob"); err == nil {
		t.Fatalf("non-owner bob must not withdraw alice's private wish")
	}
	if err := sea2.WithdrawWishDurable(w.ID, "alice"); err != nil {
		t.Fatalf("owner withdraw after restart failed: %v", err)
	}
	if err := sea2.WithdrawWishDurable(w.ID, "alice"); err == nil {
		t.Fatalf("second withdraw should return ERR_WISH_NOT_FOUND")
	}
	if err := sea2.Close(); err != nil {
		t.Fatalf("close 2: %v", err)
	}

	// Reopen a third time: withdrawn private wish must remain gone forever.
	sea3, err := OpenDistributedWishSea(dir, &key)
	if err != nil {
		t.Fatalf("open 3: %v", err)
	}
	defer sea3.Close()
	if _, err := sea3.ReadPrivateWish(w.ID); err == nil {
		t.Fatalf("withdrawn private wish resurrected after restart")
	}
	if got := sea3.PublicWishes(); len(got) != 0 {
		t.Fatalf("public list must remain empty: %+v", got)
	}
}

func TestWinACLBuiltinAdminLAAliasOnlyForRID500(t *testing.T) {
	adminSID := "S-1-5-21-111-222-333-500"
	sddl := "O:LAD:P(A;;FA;;;LA)"
	if probs := aclLooseReasons(sddl, adminSID); len(probs) != 0 {
		t.Fatalf("expected LA alias accepted for -500 user, got %v", probs)
	}
	if probs := aclLooseReasons(sddl, testUserSID); len(probs) == 0 {
		t.Fatalf("expected LA alias rejected for non-500 user %s", testUserSID)
	}
}
