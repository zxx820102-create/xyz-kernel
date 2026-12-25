package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

// 再导一次更新的导出：每句只有一份，忘掉的不回来。这里是各个测试共用的小工具。

type aMsg struct {
	id, role, text string
	at             int64
}

func againTime(m aMsg) string { return time.Unix(m.at, 0).UTC().Format(timeLayout) }

type aChat struct {
	id, title string
	msgs      []aMsg
}

// exportJSON 按官方导出的样子写出来：新对话在前。
func exportJSON(t testing.TB, kind string, chats []aChat) []byte {
	t.Helper()
	list := []any{}
	for _, c := range chats {
		if kind == "claude" {
			msgs := []any{}
			for _, m := range c.msgs {
				sender := map[string]string{"user": "human", "assistant": "assistant"}[m.role]
				msgs = append(msgs, map[string]any{"uuid": m.id, "sender": sender, "text": m.text, "created_at": time.Unix(m.at, 0).UTC().Format(time.RFC3339Nano)})
			}
			list = append(list, map[string]any{"uuid": c.id, "name": c.title, "chat_messages": msgs})
			continue
		}
		mapping := map[string]any{"client-created-root": map[string]any{"message": nil}}
		for _, m := range c.msgs {
			mapping[m.id] = map[string]any{"message": map[string]any{
				"author": map[string]any{"role": m.role}, "create_time": float64(m.at) + 0.25,
				"content": map[string]any{"content_type": "text", "parts": []any{m.text}}}}
		}
		list = append(list, map[string]any{"title": c.title, "conversation_id": c.id, "id": c.id, "mapping": mapping})
	}
	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// oldRows 是旧版给同一份导出的记录：编号里写的是第几段对话。alpha.6 带时间和对话号，alpha.5 及更早不带。
func oldRows(kind, sha string, chats []aChat, meta bool) []record {
	var rows []record
	for ci, c := range chats {
		for mi, m := range c.msgs {
			pos := fmt.Sprintf("cg:%d:%s", ci, m.id)
			if kind == "claude" {
				pos = fmt.Sprintf("cl:%d:%d", ci, mi)
			}
			r := makeRecord(kind, sha, pos, m.role, m.text)
			if meta {
				r["time"], r["title"], r["conv"] = againTime(m), c.title, c.id
			}
			rows = append(rows, r)
		}
	}
	return rows
}

type againFixture struct {
	kind string
	dir  string
	key  [32]byte
	meta bool
	old  []aChat
}

var againSHA = [2]string{"aa" + zeroSHA[2:], "bb" + zeroSHA[2:]}

// someChats：每段对话一问一答再加两句到处都有的短句。
func someChats(n int) []aChat {
	var out []aChat
	for i := range n {
		at := int64(1_750_000_000 - i*86400)
		say := func(j int, role, text string) aMsg {
			return aMsg{fmt.Sprintf("%08d-0000-4000-8000-%012d", i, j), role, text, at + int64(j)*60}
		}
		out = append(out, aChat{fmt.Sprintf("chat-%04d", i), fmt.Sprintf("对话%d", i), []aMsg{
			say(0, "user", "你好"),
			say(1, "assistant", fmt.Sprintf("第%d段的回答，写得长一点，好让它不会和别的对话里的话恰好一样。", i)),
			say(2, "user", "继续"),
			say(3, "assistant", fmt.Sprintf("第%d段接着说", i)),
			say(4, "user", "继续"),
		}})
	}
	return out
}

func newAgain(t *testing.T, kind string, meta bool, chats []aChat) *againFixture {
	t.Helper()
	f := &againFixture{kind: kind, dir: filepath.Join(t.TempDir(), "vault"), key: [32]byte{9}, meta: meta, old: chats}
	if _, err := ingestRecords(f.dir, f.key, oldRows(kind, againSHA[0], chats, meta), maxRecords, false); err != nil {
		t.Fatal(err)
	}
	return f
}

// forgetOld 忘掉一句，并只留下旧版会写的那种回执（只有编号的校验值）。
func (f *againFixture) forgetOld(t *testing.T, chat, msg int) {
	t.Helper()
	at := 0
	for _, c := range f.old[:chat] {
		at += len(c.msgs)
	}
	r := oldRows(f.kind, againSHA[0], f.old, f.meta)[at+msg]
	if n, err := forgetRecord(f.dir, f.key, r["id"]); err != nil || n != 1 {
		t.Fatalf("forget: %d %v", n, err)
	}
	if tag := saidTag(r); tag != "" {
		if err := retractForget(f.dir, f.key, []string{tag}); err != nil {
			t.Fatal(err)
		}
	}
	if rows, err := readForgetReceipts(f.dir, f.key); err != nil || slices.ContainsFunc(rows, func(v forgetReceipt) bool { return v.IDMAC == receiptTag(f.key, "id", saidTag(r)) }) {
		t.Fatalf("receipt is not an old one: %v", err)
	}
}

// again 从 Studio 的入口导入，返回页面收到的数字。
func (f *againFixture) again(t *testing.T, chats []aChat) map[string]int {
	t.Helper()
	h := newStudioHandler(f.dir, f.key, "tok-again-1234567890")
	body, _ := json.Marshal(map[string]string{"filename": "conversations.json", "content": string(exportJSON(t, f.kind, chats))})
	code, j, raw := studioImport(t, h, studioLogin(t, h, "tok-again-1234567890"), string(body))
	if code != 200 {
		t.Fatalf("import: %d %s", code, raw)
	}
	return j
}

func (f *againFixture) texts(t *testing.T) []string {
	t.Helper()
	snap, err := defaultVaultCache.snapshot(f.dir, f.key)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range snap.byID {
		out = append(out, r["role"]+" "+r["text"])
	}
	slices.Sort(out)
	return out
}

func textsOf(chats []aChat, but ...string) []string {
	var out []string
	for _, c := range chats {
		for _, m := range c.msgs {
			if !slices.Contains(but, m.id) {
				out = append(out, m.role+" "+m.text)
			}
		}
	}
	slices.Sort(out)
	return out
}

func eachOldVault(t *testing.T, run func(t *testing.T, kind string, meta bool)) {
	for _, kind := range []string{"chatgpt", "claude"} {
		for _, meta := range []bool{true, false} {
			t.Run(kind+" meta="+strconv.FormatBool(meta), func(t *testing.T) { run(t, kind, meta) })
		}
	}
}

// sameOnce：库里正好是这些话，一句一份；带对话号的每条，对话号和时间都真有其事。
func (f *againFixture) sameOnce(t *testing.T, chats []aChat, but ...string) {
	t.Helper()
	got, want := f.texts(t), textsOf(chats, but...)
	if !slices.Equal(got, want) {
		t.Fatalf("库里 %d 条，应是 %d 条\n有：%q\n应：%q", len(got), len(want), got, want)
	}
	real := map[string]bool{}
	for _, c := range chats {
		for _, m := range c.msgs {
			real[c.id+againTime(m)+m.role+m.text] = true
		}
	}
	snap, err := defaultVaultCache.snapshot(f.dir, f.key)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range snap.byID {
		k := r["conv"] + r["time"] + r["role"] + r["text"]
		if r["conv"] != "" && !real[k] {
			t.Fatalf("这条的对话号或时间是别人的，或者有两份：%v", r)
		}
		delete(real, k)
	}
}

// 同一个人过一阵再导一份更新的导出：旧的认得出，只多出新的。
func TestNewerExportKeepsOneOfEach(t *testing.T) {
	newChat := aChat{"chat-new", "新的一段", []aMsg{
		{"99999999-0000-4000-8000-000000000000", "user", "你好", 1_760_000_000},
		{"99999999-0000-4000-8000-000000000001", "assistant", "这是后来才有的一段对话，和以前的都没有关系，也写得长一点。", 1_760_000_060},
		{"99999999-0000-4000-8000-000000000002", "user", "继续", 1_760_000_120},
	}}
	more := []aMsg{
		{"99999999-0000-4000-8000-000000000010", "user", "继续", 1_760_000_200},
		{"99999999-0000-4000-8000-000000000011", "assistant", "隔了几个月接着说", 1_760_000_260},
	}
	grown := func(c aChat) aChat { c.msgs = append(slices.Clone(c.msgs), more...); return c }
	renamed := func(c aChat) aChat { c.title = "改过的名字"; return c }
	old := someChats(6)
	cases := []struct {
		name   string
		newer  []aChat
		all    []aChat // 导完库里该有的
		adding int
	}{
		{"新对话在前", append([]aChat{newChat}, old...), append([]aChat{newChat}, old...), 3},
		{"旧的在前、新对话在后", append(slices.Clone(old), newChat), append(slices.Clone(old), newChat), 3},
		{"中间删一段", slices.Delete(slices.Clone(old), 2, 3), old, 0},
		{"最前面删一段", old[1:], old, 0},
		{"续写了一段，它排到最前", append([]aChat{grown(old[4])}, slices.Delete(slices.Clone(old), 4, 5)...), append(slices.Delete(slices.Clone(old), 4, 5), grown(old[4])), 2},
		{"标题改名", append([]aChat{newChat, renamed(old[0])}, old[1:]...), append([]aChat{newChat}, old...), 3},
		{"只剩新的一段，旧的在平台上全删了", []aChat{newChat}, append([]aChat{newChat}, old...), 3},
	}
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				f := newAgain(t, kind, meta, old)
				if j := f.again(t, c.newer); j["added"] != c.adding || j["skipped_dup"]+j["enriched"] != len(textsOf(c.newer))-c.adding {
					t.Fatalf("第一次：%v，应新增 %d", j, c.adding)
				}
				f.sameOnce(t, c.all)
				if j := f.again(t, c.newer); j["added"] != 0 || j["enriched"] != 0 || j["skipped_dup"] != len(textsOf(c.newer)) {
					t.Fatalf("同一份再导：%v", j)
				}
				f.sameOnce(t, c.all)
			})
		}
	})
}

// 两段对话里一字不差的同一句是两条，一段里说了两遍的也是两条；库里已经翻倍过的不再加第三份。
func TestSameWordsInTwoChatsStayTwo(t *testing.T) {
	at := int64(1_750_000_000)
	long := "请把下面这段话翻译成英文，语气要正式一点，不要增加原文没有的意思。"
	say := func(chat, n int, text string) aMsg {
		return aMsg{fmt.Sprintf("%08d-0000-4000-8000-%012d", chat, n), "user", text, at + int64(chat*1000+n)}
	}
	old := append([]aChat{{"chat-a", "甲", []aMsg{say(1, 0, long), say(1, 1, "好的"), say(1, 2, "好的")}}}, someChats(2)...)
	newer := append([]aChat{{"chat-b", "乙", []aMsg{say(2, 0, long), say(2, 1, "好的")}}}, old...)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := newAgain(t, kind, meta, old)
		if j := f.again(t, newer); j["added"] != 2 {
			t.Fatalf("另一段对话里的两句应是新的：%v", j)
		}
		f.sameOnce(t, newer)
		// 甲在平台上删了：乙的话不能顶掉甲的。只有一种分不出：没有时间和对话号的旧
		// Claude 记录，乙又在同一个位置从头说着一模一样的话。
		if kind == "claude" && !meta {
			return
		}
		g := newAgain(t, kind, meta, old)
		if j := g.again(t, slices.Delete(slices.Clone(newer), 1, 2)); j["added"] != 2 {
			t.Fatalf("甲已删时：%v", j)
		}
		g.sameOnce(t, newer)
	})
}

func TestAlreadyDoubledVaultGetsNoThirdCopy(t *testing.T) {
	old := someChats(4)
	newer := append(someChats(5)[4:], old...)
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		f := newAgain(t, kind, meta, old)
		if kind == "claude" && meta { // 旧版在这里会撞上「同编号、不同时间」，整份导不进来
			return
		}
		if _, err := ingestRecords(f.dir, f.key, oldRows(kind, againSHA[1], newer, meta), maxRecords, false); err != nil {
			t.Fatal(err)
		}
		before := len(f.texts(t))
		if j := f.again(t, newer); j["added"] != 0 || len(f.texts(t)) != before {
			t.Fatalf("翻倍过的库又多了：%v（%d → %d）", j, before, len(f.texts(t)))
		}
	})
}

// 旧版的编号会让两段对话的开头「你好」撞成同一个编号、时间却不同，整份 Claude 导出都导不进来。
func TestClaudeGreetingInNewChatDoesNotStopTheImport(t *testing.T) {
	old := someChats(2)
	f := newAgain(t, "claude", true, old)
	newer := append([]aChat{{"chat-new", "新", []aMsg{{"99999999-0000-4000-8000-000000000000", "user", "你好", 1_760_000_000}}}}, old...)
	if j := f.again(t, newer); j["added"] != 1 {
		t.Fatalf("应只多一句：%v", j)
	}
	f.sameOnce(t, newer)
}
