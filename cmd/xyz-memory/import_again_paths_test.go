package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// 每一条导入的路都认得同一句：拖进 Studio、import-folder、官方 zip、新旧两份放一起、合并两卷。

func (f *againFixture) folder(t *testing.T, files map[string][]byte) string {
	t.Helper()
	src := t.TempDir()
	for name, raw := range files {
		if err := os.WriteFile(filepath.Join(src, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	notice := captureStderr(t, func() {
		if err := importFolderToDir(vaultRef{key: "k", dir: f.dir}, src, "", f.key, &out); err != nil {
			t.Fatal(err)
		}
	})
	return out.String() + notice
}

func TestEveryWayInKnowsOldRecords(t *testing.T) {
	old := someChats(5)
	newer := moved(old)
	all := append([]aChat{old[0]}, newer...)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		older, newest := exportJSON(t, kind, old), exportJSON(t, kind, newer)
		for name, files := range map[string]map[string][]byte{
			"import-folder":        {"conversations.json": newest},
			"官方 zip，对话分成两个文件":      {"export.zip": makeZip(t, zipFile{"conversations-000.json", exportJSON(t, kind, newer[:4])}, zipFile{"conversations-001.json", exportJSON(t, kind, newer[4:])})},
			"新旧两份放在同一个文件夹":         {"a.json": older, "b.json": newest},
			"同一份导出，zip 和 json 都放了": {"a.zip": makeZip(t, zipFile{"conversations.json", newest}), "b.json": newest},
		} {
			t.Run(name, func(t *testing.T) {
				f := newAgain(t, kind, meta, old)
				f.forgetOld(t, 3, 1)
				if said := f.folder(t, files); !strings.Contains(said, "条之前忘掉过，这次批量导入没有带回") || !strings.Contains(said, "已算在上面的 skipped 里") {
					t.Fatalf("没说有忘掉的没带回：%s", said)
				}
				f.sameOnce(t, all, old[3].msgs[1].id)
			})
		}
	})
}

// 旧记录散在几卷里、还压缩过一次，也认得。
func TestManyVolumesAndCompactStillRecognised(t *testing.T) {
	old := someChats(6)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := &againFixture{kind: kind, dir: filepath.Join(t.TempDir(), "vault"), key: [32]byte{9}, meta: meta, old: old}
		if res, err := ingestRecords(f.dir, f.key, oldRows(kind, againSHA[0], old, meta), 7, false); err != nil || res.Written < 4 {
			t.Fatal(res, err)
		}
		f.forgetOld(t, 1, 3)
		f.again(t, moved(old))
		if _, err := compactVaultDir(f.dir, f.key, filepath.Join(t.TempDir(), "archive"), true, maxRecords); err != nil {
			t.Fatal(err)
		}
		if j := f.again(t, moved(old)); j["added"] != 0 || j["blocked_forgotten"] != 1 {
			t.Fatalf("压缩后再导：%v", j)
		}
		f.sameOnce(t, append([]aChat{old[0]}, moved(old)...), old[1].msgs[3].id)
	})
}

// merge：旧版写的一卷和新版写的一卷合起来，同一句一份；忘掉过的不借它回来。
func TestMergeKnowsTheSameSentenceUnderTwoIDs(t *testing.T) {
	old := someChats(3)
	f := newAgain(t, "chatgpt", true, old)
	other := &againFixture{kind: "chatgpt", dir: filepath.Join(t.TempDir(), "other"), key: f.key}
	other.again(t, moved(old))
	gone := oldRows("chatgpt", againSHA[0], old, true)[8]
	if n, err := forgetRecord(f.dir, f.key, gone["id"]); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	a, _ := listVaultVolumes(f.dir)
	b, _ := listVaultVolumes(other.dir)
	kp := filepath.Join(t.TempDir(), "k")
	if err := os.WriteFile(kp, f.key[:], 0o600); err != nil {
		t.Fatal(err)
	}
	joined := filepath.Join(f.dir, "vol-joined.xyze")
	if err := run([]string{"merge", "--key", kp, "--in", a[0], "--with", b[0], "--out", joined}, nil, &bytes.Buffer{}, false, false); err != nil {
		t.Fatal(err)
	}
	f.sameOnce(t, append([]aChat{old[0]}, moved(old)...), old[1].msgs[3].id)
}

// 后来续写的几句，「看前后」要接在当初那半段后面，不是接在别的对话后面。
func TestAroundJoinsWhatALaterExportAdded(t *testing.T) {
	old := someChats(4)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := newAgain(t, kind, meta, old)
		f.again(t, moved(old))
		snap, err := defaultVaultCache.snapshot(f.dir, f.key)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(snap.order, func(id string) bool { return snap.byID[id]["text"] == "后来又补了一句" })
		res, err := searchVaultContext(f.dir, f.key, searchOpts{Around: snap.order[at], K: 5})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range res.Matches[:6] {
			got = append(got, m.Text)
		}
		want := []string{}
		for _, m := range moved(old)[3].msgs {
			want = append(want, m.text)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("前后是 %q\n应是 %q", got, want)
		}
		for i, id := range snap.order {
			if snap.seq[id] != i {
				t.Fatalf("seq[%s]=%d，应是 %d", id[:8], snap.seq[id], i)
			}
		}
	})
}

// 旧版下拉框里选错过来源的，换成更新的导出也认得。
func TestOldSourceLabelStillRecognisedInNewerExport(t *testing.T) {
	old := someChats(4)
	for _, meta := range []bool{true, false} {
		f := newAgain(t, "claude", meta, old)
		f.dir = filepath.Join(t.TempDir(), "vault")
		var rows []record
		for ci, c := range old {
			for mi, m := range c.msgs {
				r := oldRows("claude", againSHA[0], old, meta)[ci*5+mi]
				id := (seat{conv: ci, kind: "cl", node: string(rune('0' + mi))}).oldID("deepseek", r).at(ci)
				r["id"], r["source"] = id, "deepseek"
				rows = append(rows, r)
				_ = m
			}
		}
		if _, err := ingestRecords(f.dir, f.key, rows, maxRecords, false); err != nil {
			t.Fatal(err)
		}
		if j := f.again(t, moved(old)); j["added"] != len(textsOf(moved(old)))-15 {
			t.Fatalf("meta=%v：%v", meta, j)
		}
		f.sameOnce(t, append([]aChat{old[0]}, moved(old)...))
	}
}

// 别的工具（scripts/memory）写的老记录，编号里没有第几段：一段里有一句够长的对得上，
// 才整段一条抵一条地认；只有「你好」对得上的新对话不算。
func TestRecordsFromTheScriptAreRecognisedByContent(t *testing.T) {
	old := someChats(3)
	f := &againFixture{kind: "chatgpt", dir: filepath.Join(t.TempDir(), "vault"), key: [32]byte{9}}
	var rows []record
	for _, c := range old {
		for _, m := range c.msgs {
			rows = append(rows, makeRecord("chatgpt", againSHA[0], "script "+m.id, m.role, m.text))
		}
	}
	if _, err := ingestRecords(f.dir, f.key, rows, maxRecords, false); err != nil {
		t.Fatal(err)
	}
	hello := aChat{"chat-new", "新", []aMsg{{"99999999-0000-4000-8000-000000000000", "user", "你好", 1_760_000_000}}}
	if j := f.again(t, append([]aChat{hello}, old...)); j["added"] != 1 || j["enriched"] != 15 {
		t.Fatalf("%v", j)
	}
	f.sameOnce(t, append([]aChat{hello}, old...))
}
