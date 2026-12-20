package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 旧库永远读得出：testdata/vault-compat 下每份夹具都是某一版 xyz-memory 亲手写的库
// （生成方法见那里的 README.md 和 gen.sh）。当前代码必须读出全部记录、逐字节一致，
// 被 forget / drop 的那条一处都不出现。以后任何格式改动读不出旧夹具，这里就红。

const (
	compatRoot      = "testdata/vault-compat"
	compatForgotten = "fc859594dc6c2386dbee432f1a11011d4d86d2e1bc32b48c289be98dd624e977"
	compatForgetTag = "FORGET-ME-7f3a"
)

// 每份夹具的目录名，按版本先后；发新版时在末尾加一个。
var compatFixtures = []string{"alpha2", "alpha3", "alpha4", "main-e0c299f"}

// 夹具是那一版写下的原样字节；重生成会让测试失去意义，所以把哈希钉在这里。
var compatFixtureSHA256 = map[string]string{
	"alpha2/vault/vol-0001.xyze":                            "29307aec3fac1d97c08199784fea363a29e6756b59a32f89167589301a6abbbc",
	"alpha2/vault/vol-0002.xyze":                            "6b78fbc11ff239bbaafa523a5a6daac3f8783b750ac0f4ab1bc4514d02c28089",
	"alpha3/vault/vol-0001.xyze":                            "87cb4a4494ab365e26e2321ba1a1c15855c7fc5e36e38cd89c9a38ce8f2407b5",
	"alpha3/vault/vol-0002.xyze":                            "d6458e7c1c800e9a3af4df26f0c4f741ab264a99027290bb4dcf0cbc95695ae8",
	"alpha4/vault/vol-20261220T182336Z-19027864.xyze":       "3e8552828c9bfe02e4a5c1a1dadfa8e5ed418e943fe4c9dc1e6e75a73b454c78",
	"alpha4/vault/vol-20261220T182336Z-dddcdcec.xyze":       "5e5ec32b97fd9cb13290d8ca20f2e22c81d6ba232d605fe153392dcdc6a524be",
	"main-e0c299f/vault/forget-receipts.xyze":               "1eab47125b9257c2785da8fefad2773da2d0c19bef7ef5c90e8ae8d74049b6fe",
	"main-e0c299f/vault/vol-20261220T173455Z-19027864.xyze": "6da93be60d869648e82705a93d757b39320e3b093c2d3f1b529f8d9be45f9f2b",
	"main-e0c299f/vault/vol-20261220T173455Z-b4fe3bca.xyze": "a159395fe0cb4b02ade8d5928f7f551c80bf619c16cfb133e09847d62a41e8a6",
	"main-e0c299f/vault/vol-20261220T173455Z-dddcdcec.xyze": "e86a26e4debfe6a36a2083797a55759f76ae1b9a882f5e5824279b9f34669e84",
	"alpha2/TEST-ONLY-NOT-A-REAL-KEY.bin":                   "26d72347dbede0938ba8236f9636b68e3f93e858b0e6eb6d994fa2a45c0025c0",
	"alpha3/TEST-ONLY-NOT-A-REAL-KEY.bin":                   "26d72347dbede0938ba8236f9636b68e3f93e858b0e6eb6d994fa2a45c0025c0",
	"alpha4/TEST-ONLY-NOT-A-REAL-KEY.bin":                   "26d72347dbede0938ba8236f9636b68e3f93e858b0e6eb6d994fa2a45c0025c0",
	"main-e0c299f/TEST-ONLY-NOT-A-REAL-KEY.bin":             "26d72347dbede0938ba8236f9636b68e3f93e858b0e6eb6d994fa2a45c0025c0",
}

type compatRow struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	SourceSHA256 string `json:"source_sha256"`
	Role         string `json:"role"`
	Text         string `json:"text"`
	Visibility   string `json:"visibility"`
}

func (c compatRow) fields() map[string]string {
	return map[string]string{"id": c.ID, "source": c.Source, "source_sha256": c.SourceSHA256,
		"role": c.Role, "text": c.Text, "visibility": c.Visibility}
}

// 期望值只来自明文输入文件，用 encoding/json 解析，不经过被测的 decode。
func compatInputs(t *testing.T) map[string]compatRow {
	t.Helper()
	want := map[string]compatRow{}
	for _, name := range []string{"input-1.json", "input-2.json"} {
		raw, err := os.ReadFile(filepath.Join(compatRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct{ Records []compatRow }
		if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Records) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
		for _, r := range doc.Records {
			want[r.ID] = r
		}
	}
	if _, ok := want[compatForgotten]; !ok {
		t.Fatal("input no longer contains the record the fixtures forgot")
	}
	delete(want, compatForgotten)
	return want
}

// Git 检出的文件是 0644，钥匙和卷要求私有权限，所以复制进临时目录再读。
func stageCompatFixture(t *testing.T, name string) (string, [32]byte, map[string]string) {
	t.Helper()
	src := filepath.Join(compatRoot, name)
	dir := filepath.Join(t.TempDir(), "vault")
	if err := core.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(src, "vault"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("fixture %s has no vault: %v", name, err)
	}
	copyPrivate := func(from, to string) {
		raw, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := writePrivateBytes(to, raw); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range entries {
		copyPrivate(filepath.Join(src, "vault", e.Name()), filepath.Join(dir, e.Name()))
	}
	keyPath := filepath.Join(filepath.Dir(dir), "test.key")
	copyPrivate(filepath.Join(src, "TEST-ONLY-NOT-A-REAL-KEY.bin"), keyPath)
	key, err := loadKey(keyPath)
	if err != nil {
		t.Fatalf("fixture %s key: %v", name, err)
	}
	notes := map[string]string{}
	if raw, err := os.ReadFile(filepath.Join(src, "notes.json")); err == nil {
		var doc struct{ Notes []struct{ ID, Text string } }
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, n := range doc.Notes {
			notes[n.ID] = n.Text
		}
	}
	return dir, key, notes
}

func TestVaultCompatFixturesPinned(t *testing.T) {
	for rel, want := range compatFixtureSHA256 {
		raw, err := os.ReadFile(filepath.Join(compatRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("fixture file %s missing: %v", rel, err)
		}
		if got := sha256HexBytes(raw); got != want {
			t.Fatalf("fixture file %s changed (%s); never regenerate an old fixture, add a new one", rel, got)
		}
	}
}

func TestVaultCompatOldVaultsStayReadable(t *testing.T) {
	want := compatInputs(t)
	for _, name := range compatFixtures {
		t.Run(name, func(t *testing.T) {
			dir, key, notes := stageCompatFixture(t, name)
			checkCompatRecords(t, dir, key, want, notes)
			checkCompatForgotten(t, dir, key, len(notes) > 0)
		})
	}
}

func checkCompatRecords(t *testing.T, dir string, key [32]byte, want map[string]compatRow, notes map[string]string) {
	t.Helper()
	byID, _, _, err := loadAllVolumeRecords(dir, key)
	if err != nil {
		t.Fatalf("current code cannot read this old vault: %v", err)
	}
	if len(byID) != len(want)+len(notes) {
		t.Fatalf("read %d records, want %d", len(byID), len(want)+len(notes))
	}
	for id, w := range want {
		got, ok := byID[id]
		if !ok || len(got) != 6 {
			t.Fatalf("record %s missing or reshaped: %v", id[:12], got)
		}
		for k, v := range w.fields() {
			if !bytes.Equal([]byte(got[k]), []byte(v)) {
				t.Fatalf("record %s field %s: got %q want %q", id[:12], k, got[k], v)
			}
		}
	}
	for id, text := range notes {
		if got, ok := byID[id]; !ok || !bytes.Equal([]byte(got["text"]), []byte(text)) {
			t.Fatalf("remembered note %s not read back byte for byte: %q", id[:12], got["text"])
		}
	}
	res, err := searchVaultDir(dir, key, "番茄", "", 10)
	if err != nil || len(res.Matches) != 1 || res.Total != len(byID) {
		t.Fatalf("search over old vault: %+v %v", res, err)
	}
}

// 被删的那条：逐卷解密后的明文里也不许留一个字节。
func checkCompatForgotten(t *testing.T, dir string, key [32]byte, hasReceipt bool) {
	t.Helper()
	paths, err := listVaultVolumes(dir)
	if err != nil || len(paths) == 0 {
		t.Fatalf("volumes: %v %v", paths, err)
	}
	for _, p := range paths {
		raw, err := openMemory(p, key)
		if err != nil {
			t.Fatalf("open %s: %v", filepath.Base(p), err)
		}
		if bytes.Contains(raw, []byte(compatForgetTag)) || bytes.Contains(raw, []byte(compatForgotten)) {
			t.Fatalf("forgotten record still inside %s", filepath.Base(p))
		}
		if _, err := decode(raw); err != nil {
			t.Fatalf("decode %s: %v", filepath.Base(p), err)
		}
	}
	res, err := searchVaultDir(dir, key, compatForgetTag, "", 10)
	if err != nil || len(res.Matches) != 0 {
		t.Fatalf("forgotten record found by search: %+v %v", res, err)
	}
	if hasReceipt {
		ok, err := verifyForgetReceipt(dir, key, compatForgotten)
		if err != nil || !ok {
			t.Fatalf("forget receipt not verifiable: %v %v", ok, err)
		}
		raw, _ := os.ReadFile(filepath.Join(dir, forgetReceiptFile))
		if strings.Contains(string(raw), compatForgotten) {
			t.Fatal("receipt holds the plain ID")
		}
	}
}

// 夹具里"被删那条不在"是固定数据的性质，当前 forget 坏了它也不会变；
// 所以再用当前代码对每份旧库真执行一次 forget：删掉"番茄"那条，逐卷明文里一个字节都不许留，
// 其余记录一条不少，回执能核对。
func TestVaultCompatForgetOnOldVaults(t *testing.T) {
	const victim = "753d4b7708d2bd69f5a1c57223cb2b5efd29ad2eb76039208444bacc801fd0d2" // 番茄那条
	want := compatInputs(t)
	if _, ok := want[victim]; !ok {
		t.Fatal("input no longer contains the record this test forgets")
	}
	for _, name := range compatFixtures {
		t.Run(name, func(t *testing.T) {
			dir, key, notes := stageCompatFixture(t, name)
			if n, err := forgetRecord(dir, key, victim); err != nil || n != 1 {
				t.Fatalf("forget on old vault: n=%d err=%v", n, err)
			}
			paths, err := listVaultVolumes(dir)
			if err != nil || len(paths) == 0 {
				t.Fatalf("volumes: %v %v", paths, err)
			}
			for _, p := range paths {
				raw, err := openMemory(p, key)
				if err != nil {
					t.Fatalf("open %s: %v", filepath.Base(p), err)
				}
				if bytes.Contains(raw, []byte(victim)) || bytes.Contains(raw, []byte("番茄")) {
					t.Fatalf("forgotten record still inside %s after forget", filepath.Base(p))
				}
			}
			byID, _, _, err := loadAllVolumeRecords(dir, key)
			if err != nil || len(byID) != len(want)-1+len(notes) {
				t.Fatalf("after forget read %d records (want %d): %v", len(byID), len(want)-1+len(notes), err)
			}
			if _, ok := byID[victim]; ok {
				t.Fatal("forgotten record still readable")
			}
			if ok, err := verifyForgetReceipt(dir, key, victim); err != nil || !ok {
				t.Fatalf("forget receipt not verifiable: %v %v", ok, err)
			}
		})
	}
}
