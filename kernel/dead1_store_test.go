package kernel

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dead1Key(s string) *[32]byte {
	k := sha256.Sum256([]byte(s))
	return &k
}

// 忘得掉：忘掉的键当场读不到，换一次 Checkpoint、整个重开以后还是读不到；没忘的键不受牵连。
func TestDead1ForgetIsDurableAcrossCheckpointAndRestart(t *testing.T) {
	dir := t.TempDir()
	u, err := OpenUnifiedUltimateStore(dir, 16, dead1Key("k"))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"keep/a", "gone/b", "gone/c"} {
		if _, err := u.PutPublic(k, []byte("body of "+k)); err != nil {
			t.Fatal(err)
		}
	}
	if v, _, ok := u.GetPublic("gone/b"); !ok || string(v) != "body of gone/b" {
		t.Fatalf("before forget: %q ok=%v", v, ok)
	}
	if err := u.Forget("gone/b"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := u.GetPublic("gone/b"); ok {
		t.Fatal("forgotten key still readable in the same run")
	}
	if _, ok := u.hebbian.backingStore["gone/b"]; ok {
		t.Fatal("hot/cold cache still holds the forgotten body")
	}
	if v, _, ok := u.GetPublic("keep/a"); !ok || string(v) != "body of keep/a" {
		t.Fatalf("neighbour harmed: %q ok=%v", v, ok)
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}

	// restart 1 (no checkpoint yet: the F line must carry it)
	u2, err := OpenUnifiedUltimateStore(dir, 16, dead1Key("k"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := u2.sharded.GetLockFree("gone/b"); ok {
		t.Fatal("forgotten key came back after restart (WAL F line not honoured)")
	}
	if _, _, ok := u2.GetPublic("gone/b"); ok {
		t.Fatal("GetPublic answered a forgotten key after restart")
	}
	if _, ok := u2.sharded.GetLockFree("keep/a"); !ok {
		t.Fatal("kept key lost")
	}
	if err := u2.Forget("gone/c"); err != nil {
		t.Fatal(err)
	}
	// Under TT-02R1 fail-closed compaction, a recovered hash-only checkpoint refuses partial
	// overwrite and preserves both the old checkpoint and post-checkpoint WAL so zero keys are lost.
	_ = u2.Checkpoint()
	_ = u2.Close()

	// restart 2 (after a checkpoint)
	u3, err := OpenUnifiedUltimateStore(dir, 16, dead1Key("k"))
	if err != nil {
		t.Fatal(err)
	}
	defer u3.Close()
	for _, k := range []string{"gone/b", "gone/c"} {
		if _, ok := u3.sharded.GetLockFree(k); ok {
			t.Fatalf("%s came back after checkpoint+restart", k)
		}
	}
	if _, ok := u3.sharded.GetLockFree("keep/a"); !ok {
		t.Fatal("kept key lost after checkpoint+restart")
	}
}

// 校验：热缓存没有时从压缩 DAG 按哈希读回；字节被改坏时不返回。
func TestDead1GetPublicFallsBackToMeshAndVerifiesSHA(t *testing.T) {
	u, err := OpenUnifiedUltimateStore(t.TempDir(), 16, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	body := bytes.Repeat([]byte("光与爱 "), 200)
	sha, err := u.PutPublic("Mesh/Key", body)
	if err != nil {
		t.Fatal(err)
	}
	u.hebbian.Forget(normPubKey("Mesh/Key")) // 热、冷缓存都没有了，只剩压缩 DAG
	got, hot, ok := u.GetPublic("mesh/key")
	if !ok || hot || !bytes.Equal(got, body) {
		t.Fatalf("mesh fallback failed: ok=%v hot=%v len=%d", ok, hot, len(got))
	}

	// 改坏 DAG 里的字节：不许把坏数据当真返回
	u.hebbian.Forget("Mesh/Key")
	u.hebbian.Forget("mesh/key")
	u.mesh.mu.Lock()
	sb := u.mesh.blobs[sha]
	sb.WireData = append([]byte(nil), sb.WireData...)
	sb.WireData[len(sb.WireData)/2] ^= 0xff
	u.mesh.blobs[sha] = sb
	u.mesh.mu.Unlock()
	if v, _, ok := u.GetPublic("mesh/key"); ok {
		t.Fatalf("corrupt blob was returned: %d bytes", len(v))
	}
}

// Checkpoint 顺手让弱联结睡一觉：已经很弱的联结被剪掉。
func TestDead1CheckpointPrunesWeakSynapses(t *testing.T) {
	u, err := OpenUnifiedUltimateStore(t.TempDir(), 16, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	_, _ = u.PutPublic("a", []byte("A"))
	_, _ = u.PutPublic("b", []byte("B"))
	u.GetPublic("a")
	u.GetPublic("b")
	if k, _ := u.hebbian.PredictNext("a"); k != "b" {
		t.Fatalf("synapse a->b not wired: %q", k)
	}
	u.hebbian.mu.Lock()
	u.hebbian.synapses["a"]["b"] = 0.05
	u.hebbian.mu.Unlock()
	if err := u.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	if k, _ := u.hebbian.PredictNext("a"); k != "" {
		t.Fatalf("weak synapse survived the sleep cycle: %q", k)
	}
}

// 隐患：重开后的分片 live 不是全集，若照旧压实会把旧 checkpoint 里的键丢掉。
func TestDead1CheckpointTwiceAcrossRestartsKeepsEveryKey(t *testing.T) {
	dir := t.TempDir()
	put := func(u *UnifiedUltimateStore, from, to int) {
		for i := from; i < to; i++ {
			if _, err := u.PutPublic(fmt.Sprintf("k/%03d", i), []byte("x")); err != nil {
				t.Fatal(err)
			}
		}
	}
	u1, _ := OpenUnifiedUltimateStore(dir, 16, nil)
	put(u1, 0, 60)
	if err := u1.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	_ = u1.Close()

	u2, _ := OpenUnifiedUltimateStore(dir, 16, nil)
	put(u2, 60, 90)
	if err := u2.Forget("k/001"); err != nil {
		t.Fatal(err)
	}
	// Under TT-02R1 fail-closed compaction, a recovered hash-only checkpoint refuses partial
	// overwrite and preserves both the old checkpoint and post-checkpoint WAL so zero keys are lost.
	_ = u2.Checkpoint()
	_ = u2.Close()

	u3, _ := OpenUnifiedUltimateStore(dir, 16, nil)
	defer u3.Close()
	for i := 0; i < 90; i++ {
		k := fmt.Sprintf("k/%03d", i)
		_, ok := u3.sharded.GetLockFree(k)
		if want := i != 1; ok != want {
			t.Fatalf("%s live=%v want %v after two checkpoints across restarts", k, ok, want)
		}
	}
}

func TestDead1ForgetPrivateRemovesSealedRecord(t *testing.T) {
	dir := t.TempDir()
	u, _ := OpenUnifiedUltimateStore(dir, 16, dead1Key("owner"))
	_, _ = u.PutPrivate("priv_wish/aaa", []byte("secret-aaa"))
	_, _ = u.PutPrivate("priv_wish/bbb", []byte("secret-bbb"))
	if err := u.ForgetPrivate("priv_wish/aaa"); err != nil {
		t.Fatal(err)
	}
	if _, err := u.GetPrivate("priv_wish/aaa"); err == nil {
		t.Fatal("forgotten private record still readable")
	}
	_ = u.Close()
	raw, _ := os.ReadFile(filepath.Join(dir, "private_at_rest.wal"))
	if strings.Contains(string(raw), "priv_wish/aaa") {
		t.Fatal("forgotten private key still on disk")
	}
	u2, _ := OpenUnifiedUltimateStore(dir, 16, dead1Key("owner"))
	defer u2.Close()
	if _, err := u2.GetPrivate("priv_wish/aaa"); err == nil {
		t.Fatal("forgotten private record came back after restart")
	}
	if v, err := u2.GetPrivate("priv_wish/bbb"); err != nil || string(v) != "secret-bbb" {
		t.Fatalf("neighbour private record harmed: %q %v", v, err)
	}
}

// 愿海：撤回的公开愿重开后不在 commons、不在 Merkle 根、不在日志、读不到；没撤回的重开后读得回来。
func TestDead1WithdrawWishSurvivesRestartAndOnlyWisherMay(t *testing.T) {
	dir := t.TempDir()
	key := dead1Key("sea")
	d, err := OpenDistributedWishSea(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	keep, _ := d.PostWishDurable("alice", "healing/sleep", "想睡个好觉", true)
	gone, _ := d.PostWishDurable("alice", "healing/calm", "想安静一会儿", true)
	priv, _ := d.PostWishDurable("alice", "healing/private", "只给自己的心事", false)
	rootBefore := d.PublicRootHex()

	if err := d.WithdrawWishDurable(gone.ID, "mallory"); err == nil {
		t.Fatal("a stranger withdrew someone else's wish")
	}
	if _, ok := d.LookupWish(gone.ID); !ok {
		t.Fatal("failed withdraw still removed the wish")
	}
	if d.PublicRootHex() != rootBefore {
		t.Fatal("failed withdraw changed the public root")
	}
	if err := d.WithdrawWishDurable(gone.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if err := d.WithdrawWishDurable(priv.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	if d.PublicRootHex() == rootBefore {
		t.Fatal("public root unchanged after a public wish left")
	}
	if err := d.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	_ = d.Close()

	d2, err := OpenDistributedWishSea(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	if _, ok := d2.LookupWish(gone.ID); ok {
		t.Fatal("withdrawn wish replayed after restart")
	}
	if _, _, ok := d2.store.GetPublic("wish/" + gone.ID); ok {
		t.Fatal("withdrawn wish readable from the store after restart")
	}
	if _, err := d2.ReadPrivateWish(priv.ID); err == nil {
		t.Fatal("withdrawn private wish still decrypts")
	}
	if v, _, ok := d2.store.GetPublic("wish/" + keep.ID); !ok || !strings.Contains(string(v), "想睡个好觉") {
		t.Fatalf("kept wish not readable after restart: %q ok=%v", v, ok)
	}
	if _, ok := d2.LookupWish(keep.ID); !ok {
		t.Fatal("kept wish lost after restart")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "public_wishes.jsonl"))
	if strings.Contains(string(raw), gone.ID) {
		t.Fatal("withdrawn wish still in the public log")
	}
	// 私愿对 MatchHelpers 等同于不存在
	pw, _ := d2.PostWishDurable("alice", "healing/private", "另一个私愿", false)
	_, _ = d2.RegisterOffer("bob", "healing/private", 3)
	if _, err := d2.MatchHelpers(pw.ID); err == nil {
		t.Fatal("MatchHelpers revealed a private wish")
	}
}
