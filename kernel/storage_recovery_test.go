package kernel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func checkStoreErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestStoreR2Grow(t *testing.T) {
	n := NewNanoIndex(0)
	initial := len(n.slots)
	for i := 0; i < initial; i++ {
		n.Insert(fmt.Sprint(i), uint32(i))
	}
	if len(n.slots) <= initial {
		t.Fatal("no spare slot before next insert")
	}
	for i := initial; i < 70000; i++ {
		n.Insert(fmt.Sprint(i), uint32(i))
	}
	n.Insert("0", 999)
	for i := 0; i < 70000; i++ {
		doc, count, ok := n.LookupZeroAlloc(fmt.Sprint(i))
		want := uint32(1)
		if i == 0 {
			want = 2
		}
		if !ok || doc != uint32(i) || count != want {
			t.Fatalf("key %d doc=%d count=%d ok=%t", i, doc, count, ok)
		}
	}
}
func TestStoreR2NoPhantom(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenLiveCompressedShardedStore(dir, 1)
	checkStoreErr(t, err)
	s.shards[0].walPath = dir
	if _, err := s.PutNodeDurable("wish", "a", nil, []byte("not saved"), nil); err == nil {
		t.Fatal("missing append error")
	}
	if x := s.mesh.Stats(); x.NodeCount != 0 || x.UniqueBlobCount != 0 {
		t.Errorf("uncommitted node or payload visible: %+v", x)
	}
	u, err := OpenUnifiedUltimateStore(dir, 1, nil)
	checkStoreErr(t, err)
	defer u.Close()
	if _, err := u.PutPublic("   ", []byte("blank")); err == nil {
		t.Error("acknowledged unreadable blank key")
	}
	u.sharded.shards[0].walPath = dir
	if _, err := u.PutPublic("bad", []byte("not saved")); err == nil {
		t.Fatal("missing append error")
	}
	if u.mesh.Stats().UniqueBlobCount != 0 {
		t.Error("failed public write retained body")
	}
}
func TestStoreR2BadDAG(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenLiveCompressedShardedStore(dir, 1)
	checkStoreErr(t, err)
	p, err := s.PutNodeDurable("base", "a", nil, []byte("base"), nil)
	checkStoreErr(t, err)
	path := s.shards[0].walPath
	one, err := os.ReadFile(path)
	checkStoreErr(t, err)
	_, err = s.PutNodeDurable("child", "a", []string{p.NodeID}, bytes.Repeat([]byte("ab"), 200), map[string]string{"rel": p.NodeID})
	checkStoreErr(t, err)
	two, err := os.ReadFile(path)
	checkStoreErr(t, err)
	alter := func(fn func(*compWALRecord)) []byte {
		var r compWALRecord
		checkStoreErr(t, json.Unmarshal(one, &r))
		fn(&r)
		b, err := json.Marshal(r)
		checkStoreErr(t, err)
		return append(b, '\n')
	}
	for name, raw := range map[string][]byte{
		"missing parent":  two[len(one):],
		"missing newline": two[:len(two)-1],
		"bad JSON":        append([]byte("{\n"), two...),
		"bad node":        alter(func(r *compWALRecord) { r.Node.Author = "other" }),
		"bad raw":         alter(func(r *compWALRecord) { r.WireB64 = "YWJjZA==" }),
		"bad length":      alter(func(r *compWALRecord) { r.RawSize++ }),
		"bad base64":      alter(func(r *compWALRecord) { r.WireB64 = "!" }),
	} {
		t.Run(name, func(t *testing.T) {
			checkStoreErr(t, os.WriteFile(path, raw, 0600))
			if _, err := OpenLiveCompressedShardedStore(dir, 1); err == nil {
				t.Error("opened damaged graph")
			}
			if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, raw) {
				t.Errorf("log modified: %v", err)
			}
		})
	}
}
func TestStoreR2MiddleWAL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shard_00", "shard.wal")
	checkStoreErr(t, os.MkdirAll(filepath.Dir(path), 0700))
	raw := []byte(formatWALLine("P", "a") + "bad\n" + formatWALLine("P", "b"))
	checkStoreErr(t, os.WriteFile(path, raw, 0600))
	if s, err := OpenShardedMmapWAL(dir, 1); err == nil {
		_ = s.Close()
		t.Error("accepted middle corruption")
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, raw) {
		t.Errorf("WAL lost suffix: %v", err)
	}
}
func TestStoreR2WishRecompact(t *testing.T) {
	dir := t.TempDir()
	var ids []string
	for i := 0; i < 3; i++ {
		s, err := OpenDistributedWishSea(dir, nil)
		checkStoreErr(t, err)
		for _, id := range ids {
			if _, ok := s.ReadPublicWish(id); !ok {
				t.Fatalf("lost wish %q", id)
			}
		}
		for j := 0; j < 24; j++ {
			w, err := s.PostWishDurable("user", "tag", fmt.Sprintf("wish %d-%d", i, j), true)
			checkStoreErr(t, err)
			ids = append(ids, w.ID)
		}
		err = s.Checkpoint()
		checkStoreErr(t, s.Close())
		if err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
	}
}
