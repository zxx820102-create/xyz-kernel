package kernel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 「只给自己」的愿要能一条不少地读回来：重开以后还在、先写的在前、撤回的没了、打不开的报数。
func TestPrivateWishesReadBackInOrder(t *testing.T) {
	dir := t.TempDir()
	key := [32]byte{7}
	open := func() *DistributedWishSea {
		sea, err := OpenDistributedWishSea(dir, &key)
		if err != nil {
			t.Fatal(err)
		}
		return sea
	}
	sea := open()
	ids := map[string]string{}
	for _, text := range []string{"丙", "甲", "乙", "丁"} {
		w, err := sea.PostWishDurable("me", "t", text, false)
		if err != nil {
			t.Fatal(err)
		}
		ids[text] = w.ID
	}
	if _, err := sea.PostWishDurable("me", "t", "公开的", true); err != nil {
		t.Fatal(err)
	}
	if err := sea.WithdrawWishDurable(ids["甲"], "me"); err != nil {
		t.Fatal(err)
	}
	read := func(sea *DistributedWishSea) (string, int) {
		wishes, unreadable := sea.PrivateWishes()
		var got []string
		for _, w := range wishes {
			got = append(got, w.Description)
		}
		return strings.Join(got, ""), unreadable
	}
	if got, bad := read(sea); got != "丙乙丁" || bad != 0 {
		t.Fatalf("got %q, %d unreadable", got, bad)
	}
	_ = sea.Close()
	sea = open()
	if got, bad := read(sea); got != "丙乙丁" || bad != 0 {
		t.Fatalf("after reopen: %q, %d unreadable", got, bad)
	}
	_ = sea.Close()

	wal := filepath.Join(dir, "store", "private_at_rest.wal")
	raw, err := os.ReadFile(wal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wal, []byte(strings.Replace(string(raw), ids["乙"], ids["甲"], 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	sea = open()
	defer sea.Close()
	if got, bad := read(sea); got != "丙丁" || bad != 1 {
		t.Fatalf("a record that cannot be opened must be counted, got %q, %d unreadable", got, bad)
	}
}
