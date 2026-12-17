package kernel

import "testing"

// A read before a wish is confirmed warms the cache. All read paths must then
// return the owner's confirmation immediately, without a process restart.
func TestReadPublicWishAfterWarmConfirmation(t *testing.T) {
	sea, err := OpenDistributedWishSea(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sea.Close()
	w, err := sea.PostWishDurable("owner", "help", "demo", true)
	if err != nil {
		t.Fatal(err)
	}
	if before, ok := sea.ReadPublicWish(w.ID); !ok || before.Fulfilled {
		t.Fatalf("before: %+v ok=%v", before, ok)
	}
	if _, err = sea.ConfirmFulfilledDurable(w.ID, "owner", "helper"); err != nil {
		t.Fatal(err)
	}
	saved, ok := sea.LookupWish(w.ID)
	if !ok || !saved.Fulfilled || saved.HelperID != "helper" {
		t.Fatalf("lookup: %+v ok=%v", saved, ok)
	}
	if after, ok := sea.ReadPublicWish(w.ID); !ok || !after.Fulfilled || after.HelperID != saved.HelperID {
		t.Fatalf("public: %+v ok=%v", after, ok)
	}
}

func TestPublicOverwriteUpdatesHotAliases(t *testing.T) {
	u, err := OpenUnifiedUltimateStore(t.TempDir(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	put := func(k, v string) {
		t.Helper()
		if _, err := u.PutPublic(k, []byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		for _, k := range []string{"Note", "note", " NOTE "} {
			if got, _, ok := u.GetPublic(k); !ok || string(got) != want {
				t.Errorf("GetPublic(%q) = %q, %v; want %q", k, got, ok, want)
			}
		}
	}
	put("Note", "v1")
	check("v1")
	put("Note", "v2")
	check("v2")
	put("note", "v3")
	check("v3")
	if err := u.Forget(" NOTE "); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := u.GetPublic("Note"); ok {
		t.Fatal("forgotten note still available")
	}
	put("note", "v4")
	check("v4")
}
