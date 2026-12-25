package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func moved(old []aChat) []aChat { // 新对话在前，删一段，把最后一段续写到最前
	last := old[len(old)-1]
	last.msgs = append(slices.Clone(last.msgs), aMsg{"99999999-0000-4000-8000-000000000020", "user", "后来又补了一句", 1_760_000_000})
	return append(append(slices.Clone(someChats(len(old) + 3)[len(old):]), last), old[1:len(old)-1]...)
}

// 旧版忘掉的（回执里只有旧编号的校验值），导更新的导出也不回来，并且说得出是几条。
func TestOldReceiptsHoldAgainstNewerExport(t *testing.T) {
	old := someChats(6)
	cases := []struct {
		name string
		gone [][2]int
	}{
		{"一段里的一句", [][2]int{{3, 1}}},
		{"一段里的短句", [][2]int{{3, 2}}},
		{"续写过、挪到最前那段里的一句", [][2]int{{5, 3}}},
		{"整段都忘掉", [][2]int{{2, 0}, {2, 1}, {2, 2}, {2, 3}, {2, 4}}},
		{"两段各几句", [][2]int{{1, 0}, {1, 4}, {4, 1}}},
	}
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				f := newAgain(t, kind, meta, old)
				var ids []string
				for _, g := range c.gone {
					f.forgetOld(t, g[0], g[1])
					ids = append(ids, old[g[0]].msgs[g[1]].id)
				}
				newer := moved(old)
				for range 2 {
					j := f.again(t, newer)
					if j["blocked_forgotten"] != len(ids) || j["unsure_forgotten"] != 0 || j["added"]+j["skipped_dup"]+j["enriched"]+len(ids) != j["found"] {
						t.Fatalf("应说有 %d 条因为忘掉过没带回：%v", len(ids), j)
					}
					f.sameOnce(t, append([]aChat{old[0]}, newer...), ids...)
				}
			})
		}
	})
}

// 旧版忘掉的整段只有一句「你好」：按前后邻居推出它当年是第几段，才算它；
// 前面新来的对话同样以「你好」开头，不能替它挨着。
func TestLoneGreetingForgottenByOldVersion(t *testing.T) {
	old := someChats(5)
	old[2].msgs = old[2].msgs[:1]
	newer := moved(old)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := newAgain(t, kind, meta, old)
		f.forgetOld(t, 2, 0)
		if j := f.again(t, newer); j["blocked_forgotten"] != 1 {
			t.Fatalf("%v", j)
		}
		f.sameOnce(t, append([]aChat{old[0]}, newer...), old[2].msgs[0].id)
	})
}

// 新来的一段也只有一句「你好」：不能替别人忘掉的那句「你好」挨着。
func TestNewGreetingIsNotTakenForAForgottenOne(t *testing.T) {
	hello := aChat{"chat-new", "新", []aMsg{{"99999999-0000-4000-8000-000000000000", "user", "你好", 1_760_000_000}}}
	old := someChats(5)
	alone := someChats(5)
	alone[0].msgs = alone[0].msgs[:1]
	grown := moved(old[:4])[3] // 第 3 段续写过
	cases := []struct {
		name      string
		old       []aChat
		forgotten int
		newer     []aChat
	}{
		{"忘的是第 0 段的开头", old, 0, append([]aChat{hello}, old...)},
		{"忘的是第 0 段，整段就这一句", alone, 0, append([]aChat{hello}, alone...)},
		{"后面紧跟着续写过的第 3 段", old, 2, []aChat{hello, grown, old[0], old[1], old[2], old[4]}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAgain(t, "claude", true, c.old)
			f.forgetOld(t, c.forgotten, 0)
			raw := exportJSON(t, "claude", c.newer)
			f.folder(t, map[string][]byte{"a.json": raw, "b.json": append(raw, '\n')}) // 同一份放了两次
			f.sameOnce(t, c.newer, c.old[c.forgotten].msgs[0].id)
		})
	}
}

// 新版忘掉的：编号怎么换都认得，连那段对话只有这一句也一样。
func TestNewReceiptHoldsUnderAnyID(t *testing.T) {
	old := someChats(5)
	old[2].msgs = old[2].msgs[:1] // 整段只有一句「你好」
	for _, kind := range []string{"chatgpt", "claude"} {
		f := newAgain(t, kind, true, old)
		r := oldRows(kind, againSHA[0], old[:3], true)
		if n, err := forgetRecord(f.dir, f.key, r[len(r)-1]["id"]); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		// 只靠内容，不靠旧编号：不给出处也认得。
		rows, err := parseDirectInput("", "conversations.json", exportJSON(t, kind, moved(old)))
		if err != nil {
			t.Fatal(err)
		}
		if res, err := ingestRecords(f.dir, f.key, rows, maxRecords, false); err != nil || res.Blocked != 1 {
			t.Fatalf("%s: %+v %v", kind, res, err)
		}
		f.sameOnce(t, append([]aChat{old[0]}, moved(old)...), old[2].msgs[0].id)
	}
}

// 新版写的回执，旧版照它自己的规矩一行一行读得懂：键、写法都没变，只是多一行。
func TestReceiptFileKeepsItsOldShape(t *testing.T) {
	f := newAgain(t, "chatgpt", true, someChats(2))
	r := oldRows("chatgpt", againSHA[0], f.old, true)[1]
	if _, err := forgetRecord(f.dir, f.key, r["id"]); err != nil {
		t.Fatal(err)
	}
	raw, err := openMemory(filepath.Join(f.dir, forgetReceiptFile), f.key)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("回执 %d 行，应是编号一行、内容标识一行", len(lines))
	}
	for _, line := range lines {
		var row struct {
			IDMAC string `json:"id_hmac_sha256,omitempty"`
			Time  string `json:"time"`
		}
		again, _ := json.Marshal(row)
		if json.Unmarshal(line, &row) != nil || !digest.MatchString(row.IDMAC) {
			t.Fatalf("旧版读不懂这一行：%s", line)
		}
		if again, _ = json.Marshal(row); !bytes.Equal(again, line) {
			t.Fatalf("旧版会当成坏行：%s", line)
		}
	}
	for _, leak := range []string{r["id"], r["text"], r["conv"], strings.TrimPrefix(saidTag(r), "said:")} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Fatalf("回执里不能有编号、正文、对话号或没加钥匙的摘要")
		}
	}
	if ok, err := verifyForgetReceipt(f.dir, f.key, r["id"]); err != nil || !ok {
		t.Fatalf("--verify-receipt 要照样认：%v %v", ok, err)
	}
}

// 忘掉聊天里的一句，再亲手写一遍：笔记存下了；以后再导入，那句聊天仍不回来，笔记也还在一份。
// 忘掉的是笔记时，亲手再写一遍就撤回，回执里不剩它的行。
func TestSayingItAgainByHandStillWorks(t *testing.T) {
	old := someChats(4)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := newAgain(t, kind, meta, old)
		f.forgetOld(t, 2, 3)
		text := old[2].msgs[3].text
		note, err := parsePastedNote([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		byHand := func(want ingestResult) {
			t.Helper()
			res, err := ingestRecords(f.dir, f.key, note, maxRecords, true)
			if err != nil || res.Added != want.Added || len(res.Resaved) != len(want.Resaved) {
				t.Fatalf("%+v %v", res, err)
			}
		}
		count := func() (n int) {
			for _, v := range f.texts(t) {
				if strings.HasSuffix(v, " "+text) {
					n++
				}
			}
			return n
		}
		byHand(ingestResult{Added: 1})
		if j := f.again(t, moved(old)); j["blocked_forgotten"] != 1 || count() != 1 {
			t.Fatalf("应只有亲手写的那一份：%v，%d 份", j, count())
		}
		before, _ := readForgetReceipts(f.dir, f.key)
		if n, err := forgetRecord(f.dir, f.key, note[0]["id"]); err != nil || n != 1 || count() != 0 {
			t.Fatal(n, err)
		}
		byHand(ingestResult{Added: 1, Resaved: []string{note[0]["id"]}})
		after, err := readForgetReceipts(f.dir, f.key)
		if err != nil || len(after) != len(before) || count() != 1 {
			t.Fatalf("撤回后回执应回到 %d 行，有 %d 行；%d 份 %v", len(before), len(after), count(), err)
		}
	})
}

// 回执比这批话都早（带一天余量）：不可能是它们，不去一个个试旧编号。
func TestReceiptOlderThanTheMessageIsNotTried(t *testing.T) {
	key := [32]byte{5}
	id := makeRecord("chatgpt", zeroSHA, "cg:7:n", "user", "旧话")["id"]
	row := func(name, at string) forgetReceipt {
		return forgetReceipt{IDMAC: receiptTag(key, "id", name), Time: at}
	}
	set := newForgottenSet(key, []forgetReceipt{
		row(id, "2026-01-02T03:04:05.1Z"),
		row("x", "2026-03-01T00:00:00.5Z"), row("said:x", "2026-03-01T00:00:00.5Z"),
	})
	if set.plainUntil != "2026-01-03T03:04:05Z" || !set.hider().has(id) || !set.hider().has("said:x") || set.hider().has("y") {
		t.Fatalf("plainUntil=%q", set.plainUntil)
	}
}

// 条数太多、预算用完：没核对完的照常存下，并且说得出是几条，不装作都查过。
func TestRunningOutOfTriesIsSaid(t *testing.T) {
	defer func(v int) { searchBudget = v }(searchBudget)
	searchBudget = 40 * tryCost
	old := someChats(3)
	f := newAgain(t, "chatgpt", false, old)
	for i := range old[1].msgs {
		f.forgetOld(t, 1, i)
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "conversations.json"), exportJSON(t, "chatgpt", append(someChats(60)[3:], old...)), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	notice := captureStderr(t, func() {
		if err := importFolderToDir(vaultRef{dir: f.dir}, src, "", f.key, &out); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(notice, "没能和旧版留下的删除回执全部核对完") {
		t.Fatalf("没说有些没核对完：%q %q", out.String(), notice)
	}
}

// 乱序大杂烩：随机新增、续写、删除、忘掉，两轮更新的导出之后库里正好是该有的话。
func TestRandomNewerExports(t *testing.T) {
	for seed := range 8 {
		for _, kind := range []string{"chatgpt", "claude"} {
			for _, meta := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s meta=%v seed=%d", kind, meta, seed), func(t *testing.T) { randomAgain(t, int64(seed), kind, meta) })
			}
		}
	}
}
