package kernel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// All identities and content here are synthetic. The two "devices" are unrelated
// temporary directories. The agent roles are deterministic, not remote models.
const (
	familyOwner    = "narrator"
	familyPrivate  = "私密段落 PRIVATE-ONLY-7d2b。每逢大雨，母亲就点亮窗台的灯。"
	familyExcerpt  = "每逢大雨，母亲就点亮窗台的灯。"
	familySummary  = "雨夜的窗灯"
	familyQuestion = "那盏灯后来去了哪里？"
)

func familyCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func familyBytes(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(file)
	familyCheck(t, err)
	return b
}

func familyWrongKey(t *testing.T, dir, id string, key [32]byte) {
	t.Helper()
	s, err := OpenDistributedWishSea(dir, &key)
	familyCheck(t, err)
	defer s.Close()
	if _, err = s.ReadPrivateWish(id); err == nil {
		t.Fatal("wrong key disclosed private record")
	}
	if err = s.WithdrawWishDurable(id, familyOwner); err == nil {
		t.Fatal("wrong key removed private record")
	}
}

func familyOwnerTransfer(t *testing.T, private []byte, key, other [32]byte) {
	t.Helper()
	store := NewContentBlobStore()
	layer := NewBaseCoWLayer("owner", store)
	h := layer.Write("original.json", private)
	a := filepath.Join(t.TempDir(), "owner.xyze")
	root, err := ExportPrivateEncryptedXYZ(a, key, []*CoWLayer{layer}, store)
	familyCheck(t, err)
	b := filepath.Join(t.TempDir(), "received.xyze")
	familyCheck(t, os.WriteFile(b, familyBytes(t, a), 0600))
	if _, err = ImportPrivateEncryptedXYZ(b, other); err == nil {
		t.Fatal("other key opened owner archive")
	}
	c, err := ImportPrivateEncryptedXYZ(b, key)
	familyCheck(t, err)
	if c.RootMerkleHex != root || len(c.Branches) != 1 || c.Branches[0].Overlay["original.json"] != h || !bytes.Equal(c.Blobs[h], private) {
		t.Fatal("owner recovery differs from source")
	}
	t.Log("Owner-only archive round trip with separately held key; wrong key refused. Simulated devices.")
}

func familyCollaborate(t *testing.T, file, trustedRoot, id string) (string, string) {
	t.Helper()
	c, store, layers, err := ImportAndVerifyCapsule(file)
	familyCheck(t, err)
	base := layers["wish-sea-main"]
	if base == nil || c.RootMerkleHex != trustedRoot || len(c.Branches) != 1 || len(c.Blobs) != 1 {
		t.Fatal("unexpected public scope")
	}
	raw, _, ok := base.Read("wish/" + id + ".json")
	var excerpt CommonsWish
	if !ok || json.Unmarshal(raw, &excerpt) != nil || !excerpt.Public || excerpt.Description != familyExcerpt {
		t.Fatal("wrong excerpt")
	}
	summary := base.ForkZeroCopy("summary", "editor")
	question := base.ForkZeroCopy("question", "interviewer")
	summary.Write("review/summary.txt", []byte(familySummary))
	question.Write("review/question.txt", []byte(familyQuestion))
	if MergeParallelBranches(base, summary, question, "editor").Merged {
		t.Fatal("author approved own work")
	}
	if !MergeParallelBranches(base, summary, question, "reviewer").Merged {
		t.Fatal("independent review failed")
	}
	out := filepath.Join(t.TempDir(), "handoff.xyz")
	published, err := ExportCoWToCapsule(out, []*CoWLayer{base}, store)
	familyCheck(t, err)
	t.Log("Simulated agents: excerpt only; self-approval refused, reviewer merged summary and question.")
	return out, published.RootMerkleHex
}

func familyOffline(t *testing.T, python, file, root string, reject bool) map[string]json.RawMessage {
	t.Helper()
	// Only the stdlib reader and the public capsule are copied to this new directory.
	dir := t.TempDir()
	familyCheck(t, os.WriteFile(filepath.Join(dir, "reader.py"), familyBytes(t, "../scripts/family_reader.py"), 0600))
	familyCheck(t, os.WriteFile(filepath.Join(dir, "record.xyz"), familyBytes(t, file), 0600))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-S", "reader.py", "record.xyz", root)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if reject {
		if err == nil || !strings.Contains(stderr.String(), "refused: ValueError") || len(raw) != 0 {
			t.Fatalf("reader negative control: %v %s", err, stderr.String())
		}
		return nil
	}
	if err != nil {
		t.Fatalf("reader: %v %s", err, stderr.String())
	}
	var data map[string]json.RawMessage
	familyCheck(t, json.Unmarshal(raw, &data))
	return data
}

func familyResume(t *testing.T, python, file, root, id string) {
	t.Helper()
	got := familyOffline(t, python, file, root, false)
	var w CommonsWish
	var summary, question string
	familyCheck(t, json.Unmarshal(got["wish/"+id+".json"], &w))
	familyCheck(t, json.Unmarshal(got["review/summary.txt"], &summary))
	familyCheck(t, json.Unmarshal(got["review/question.txt"], &question))
	if len(got) != 3 || w.ID != id || w.Description != familyExcerpt || summary != familySummary || question != familyQuestion {
		t.Fatal("another reader could not continue the interview")
	}
	familyOffline(t, python, file, strings.Repeat("0", 64), true)
	broken := familyBytes(t, file)
	broken[len(broken)-1] ^= 1
	changed := filepath.Join(t.TempDir(), "changed.xyz")
	familyCheck(t, os.WriteFile(changed, broken, 0600))
	familyOffline(t, python, changed, root, true)
	t.Log("Standalone Python reader recovered exact public excerpt, summary and next question. Wrong root and changed file rejected.")
}

func TestFamilyHistoryHandoff(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil && os.Getenv("XYZ_FAMILY_REQUIRED") != "1" {
		t.Skip("family reader needs python3; use scripts/family_handoff.sh to require it")
	}
	familyCheck(t, err)
	var key, other [32]byte
	_, err = rand.Read(key[:])
	familyCheck(t, err)
	_, err = rand.Read(other[:])
	familyCheck(t, err)
	dir := t.TempDir()
	s, err := OpenDistributedWishSea(dir, &key)
	familyCheck(t, err)
	oldRoot := s.PublicRootHex()
	original, err := s.PostWishDurable(familyOwner, "interview/full", familyPrivate, false)
	familyCheck(t, err)
	if len(s.PublicWishes()) != 0 || oldRoot != s.PublicRootHex() {
		t.Fatal("private write changed public state")
	}
	if _, ok := s.ReadPublicWish(original.ID); ok {
		t.Fatal("original available through public read")
	}
	familyCheck(t, s.Close())
	wal := familyBytes(t, filepath.Join(dir, "store", "private_at_rest.wal"))
	if len(wal) == 0 || bytes.Contains(wal, []byte("PRIVATE-ONLY")) {
		t.Fatal("unexpected private WAL")
	}
	familyWrongKey(t, dir, original.ID, other)
	s, err = OpenDistributedWishSea(dir, &key)
	familyCheck(t, err)
	full, err := s.ReadPrivateWish(original.ID)
	familyCheck(t, err)
	var source CommonsWish
	familyCheck(t, json.Unmarshal(full, &source))
	if source != original || !strings.Contains(source.Description, familyExcerpt) {
		t.Fatal("private restore mismatch")
	}
	familyOwnerTransfer(t, full, key, other)
	// Human approval of exactly this selection is assumed, not inferred or automated.
	excerpt, err := s.PostWishDurable(familyOwner, "interview/approved", familyExcerpt, true)
	familyCheck(t, err)
	if err = s.WithdrawWishDurable(excerpt.ID, "editor"); err == nil {
		t.Fatal("non-owner withdrawal succeeded")
	}
	publicFile := filepath.Join(t.TempDir(), "public.xyz")
	c, err := s.ExportPublicSeaToXYZ(publicFile, "narrator")
	familyCheck(t, err)
	if len(c.Blobs) != 1 {
		t.Fatal("publication must contain only the approved excerpt")
	}
	handoff, root := familyCollaborate(t, publicFile, c.RootMerkleHex, excerpt.ID)
	familyResume(t, python, handoff, root, excerpt.ID)
	familyCheck(t, s.WithdrawWishDurable(excerpt.ID, familyOwner))
	if _, err = s.ReadPrivateWish(original.ID); err != nil {
		t.Fatal("excerpt withdrawal removed private original")
	}
	familyCheck(t, s.WithdrawWishDurable(original.ID, familyOwner))
	familyCheck(t, s.Close())
	s, err = OpenDistributedWishSea(dir, &key)
	familyCheck(t, err)
	defer s.Close()
	if _, err = s.ReadPrivateWish(original.ID); err == nil {
		t.Fatal("withdrawn original came back")
	}
	if _, ok := s.ReadPublicWish(excerpt.ID); ok || len(s.PublicWishes()) != 0 {
		t.Fatal("withdrawn excerpt came back")
	}
	refreshed := filepath.Join(t.TempDir(), "new.xyz")
	cleared, err := s.ExportPublicSeaToXYZ(refreshed, "narrator")
	familyCheck(t, err)
	if len(familyOffline(t, python, refreshed, cleared.RootMerkleHex, false)) != 0 {
		t.Fatal("withdrawn excerpt in new export")
	}
	if len(familyOffline(t, python, handoff, root, false)) != 3 {
		t.Fatal("old offline copy unexpectedly inaccessible")
	}
	t.Log("Cold restart: both records absent; new export empty. An old copy remains readable. No remote erasure claim.")
}
