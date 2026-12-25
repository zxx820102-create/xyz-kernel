package main

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// volume 把几条记录直接封成一卷放进库里：像从另一台电脑或旧备份拷进来的。
func (f *againFixture) volume(t *testing.T, name string, rows []record) string {
	t.Helper()
	raw, err := encodeRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(f.dir, "vol-"+name+".xyze")
	if err := seal(path, f.key, raw); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *againFixture) cli(t *testing.T, args ...string) (string, error) {
	t.Helper()
	kp := filepath.Join(filepath.Dir(f.dir), "k")
	if err := os.WriteFile(kp, f.key[:], 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := run(append(args, "--key", kp, "--dir", f.dir), nil, &out, false, false)
	return out.String(), err
}

func (f *againFixture) snap(t *testing.T) *vaultSnapshot {
	t.Helper()
	snap, err := defaultVaultCache.snapshot(f.dir, f.key)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func rowOf(rows []record, m aMsg) record {
	return rows[slices.IndexFunc(rows, func(r record) bool { return r["text"] == m.text && r["time"] == againTime(m) })]
}

// 忘掉以后，把另一台电脑里同一句、换了编号的卷放进来：不再显示，说得出还留着，
// 核对和再忘一次都认得，亲手再写一遍也还能记回。
func TestForgottenStaysHiddenUnderAnotherID(t *testing.T) {
	old := someChats(3)
	gone := old[1].msgs[3]
	f := newAgain(t, "chatgpt", true, old)
	id := rowOf(oldRows("chatgpt", againSHA[0], old, true), gone)["id"]
	if n, err := forgetRecord(f.dir, f.key, id); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	stable, err := parseDirectInput("", "c.json", exportJSON(t, "chatgpt", old))
	if err != nil {
		t.Fatal(err)
	}
	shifted := oldRows("chatgpt", againSHA[1], append(someChats(4)[3:], old...), true)
	vols := []string{f.volume(t, "z-other-computer", stable), f.volume(t, "z-old-backup", shifted)}
	f.sameOnce(t, append(someChats(4)[3:], old...), gone.id)
	copyA, copyB := rowOf(stable, gone)["id"], rowOf(shifted, gone)["id"]

	if out, _ := f.cli(t, "forget", copyA, "--verify-receipt"); !strings.Contains(out, "已经忘掉过") {
		t.Fatalf("--verify-receipt：%s", out)
	}
	if out, err := f.cli(t, "forget", copyA[:12]); !errors.Is(err, errForgetPending) || !strings.Contains(out, "已经忘记过") || !strings.Contains(out, "vol-z-other-computer.xyze") {
		t.Fatalf("预览：%v %s", err, out)
	}
	if out, err := f.cli(t, "forget", copyA, "--yes"); err != nil || !strings.Contains(out, "已删除 1 条") {
		t.Fatalf("%v %s", err, out)
	}
	for _, v := range vols { // 一次清掉所有旧卷里的
		if raw, err := openMemory(v, f.key); err != nil || bytes.Contains(raw, []byte(copyA)) || bytes.Contains(raw, []byte(copyB)) {
			t.Fatalf("%s 里还留着：%v", filepath.Base(v), err)
		}
	}
	if n := len(f.snap(t).hidden); n != 0 {
		t.Fatalf("还说有 %d 份藏着", n)
	}
	for _, one := range []string{id, copyA, copyB} {
		if out, _ := f.cli(t, "forget", one, "--verify-receipt"); !strings.Contains(out, "找到这条 ID 的删除回执") {
			t.Fatalf("回执认不出 %s", one[:8])
		}
	}
	note, _ := parsePastedNote([]byte(gone.text))
	if res, err := ingestRecords(f.dir, f.key, note, maxRecords, true); err != nil || res.Added != 1 || f.snap(t).byID[note[0]["id"]] == nil {
		t.Fatalf("亲手再写一遍：%+v %v", res, err)
	}
}

// 直接读一个卷文件（show、list、find、merge）和读整个库说的一样。
func TestFileReadsAgreeOnForgottenUnderAnotherID(t *testing.T) {
	old := someChats(2)
	f := newAgain(t, "chatgpt", true, old)
	rows := oldRows("chatgpt", againSHA[1], append(someChats(3)[2:], old...), true)
	gone := old[0].msgs[1]
	if _, err := forgetRecord(f.dir, f.key, rowOf(oldRows("chatgpt", againSHA[0], old, true), gone)["id"]); err != nil {
		t.Fatal(err)
	}
	left := dropForgotten(f.key, slices.Clone(rows), f.dir)
	if len(left) != len(rows)-1 || slices.ContainsFunc(left, func(r record) bool { return r["text"] == gone.text }) {
		t.Fatalf("%d 条，应是 %d 条", len(left), len(rows)-1)
	}
}

// 撤回要连内容标识那一行一起撤：不然它还会被自己的标识藏着。
func TestRetractTakesTheContentMarkToo(t *testing.T) {
	old := someChats(2)
	f := newAgain(t, "chatgpt", true, old)
	rows := oldRows("chatgpt", againSHA[0], old, true)
	for _, r := range rows[1:3] {
		if _, err := forgetRecord(f.dir, f.key, r["id"]); err != nil {
			t.Fatal(err)
		}
	}
	if err := retractForget(f.dir, f.key, []string{rows[1]["id"]}); err != nil {
		t.Fatal(err)
	}
	f.volume(t, "z-back", rows)
	f.sameOnce(t, old, old[0].msgs[2].id)
}

// alpha.5 存过一次（没有时间和对话号），alpha.6 又存了一次更新的：再导一次，
// 老的那份补上时间和对话号，两份当一份看；只有短句的对话也一样。
func TestUndatedAndDatedCopiesBecomeOne(t *testing.T) {
	t.Run("长句", func(t *testing.T) { undatedAndDated(t, someChats(5)) })
	t.Run("AI 的话也短", func(t *testing.T) {
		old := someChats(5)
		for i := range old {
			old[i].msgs[1].text = fmt.Sprintf("第%d段答", i)
		}
		undatedAndDated(t, old)
	})
}

func undatedAndDated(t *testing.T, old []aChat) {
	old[3].msgs = []aMsg{old[3].msgs[0], old[3].msgs[2]}
	newer := moved(old)
	all := append([]aChat{old[0]}, newer...)
	for kind, enriched := range map[string]int{"chatgpt": 17, "claude": 6} {
		f := newAgain(t, kind, false, old)
		f.volume(t, "z-alpha6", oldRows(kind, againSHA[1], newer, true))
		if len(f.texts(t)) == len(textsOf(all)) {
			t.Fatal("前提不对：这时还看不出是两份")
		}
		if j := f.again(t, newer); j["added"] != 0 || j["enriched"] != enriched {
			t.Fatalf("%s：%v，应只给 %d 条旧的补上时间", kind, j, enriched)
		}
		if kind == "chatgpt" {
			f.sameOnce(t, all)
		}
		// Claude 的短句，alpha.6 存的时候就和别的对话同一位置的那句撞成了一条，只看长句。
		long := func(texts []string) []string {
			return slices.DeleteFunc(texts, func(v string) bool { return strings.HasSuffix(v, "你好") || strings.HasSuffix(v, "继续") })
		}
		if got, want := long(f.texts(t)), long(textsOf(all)); !slices.Equal(got, want) {
			t.Fatalf("%s：%q\n应是 %q", kind, got, want)
		}
		if j := f.again(t, newer); j["added"] != 0 || j["enriched"] != 0 || j["skipped_dup"] != len(textsOf(newer)) {
			t.Fatalf("%s 再导一次：%v", kind, j)
		}
	}
}

// 整段都是短句、挪的位置又各不相同的，翻倍了也并得回来。
func TestDoubledShortChatsBecomeOne(t *testing.T) {
	old := someChats(8)
	for i := range old {
		for j := range old[i].msgs {
			old[i].msgs[j].text = fmt.Sprintf("第%d段第%d句", i, j)
		}
	}
	newer := append(append(slices.Clone(someChats(11)[8:]), old[6]), slices.Delete(slices.Clone(old), 3, 4)...)
	newer = slices.Delete(newer, 9, 10) // 第 6 段只留挪到前面的那份
	all := append([]aChat{old[3]}, newer...)
	for _, kind := range []string{"chatgpt", "claude"} {
		f := newAgain(t, kind, false, old)
		f.volume(t, "z-alpha6", oldRows(kind, againSHA[1], newer, true))
		f.again(t, newer)
		f.sameOnce(t, all)
	}
}

// twinVault：库里每句两份、两个编号，返回一句话没显示的那个编号和显示的那个。
func twinVault(t *testing.T) (f *againFixture, m aMsg, hidden, shown string) {
	t.Helper()
	old := someChats(3)
	f = newAgain(t, "chatgpt", true, old)
	second := oldRows("chatgpt", againSHA[1], append(someChats(4)[3:], old...), true)
	f.volume(t, "z-second", second)
	m = old[1].msgs[1]
	hidden, shown = rowOf(second, m)["id"], rowOf(oldRows("chatgpt", againSHA[0], old, true), m)["id"]
	if snap := f.snap(t); snap.twinOf[hidden] != shown {
		t.Fatal("前提不对：应有一份没显示")
	}
	return f, m, hidden, shown
}

func (f *againFixture) change(t *testing.T, id string) string {
	t.Helper()
	note, err := keepSentence(f.dir, f.key, "", "想法变了，改成别的", []string{id}, time.Now())
	if err != nil {
		t.Fatalf("改口指到没显示的编号：%v", err)
	}
	return note
}

// 用没显示的那个编号来找、改口、忘掉，都是同一条。
func TestEitherIDOfADoubledMessageWorks(t *testing.T) {
	f, m, hidden, shown := twinVault(t)
	for _, ref := range []string{hidden, hidden[:12]} {
		res, err := searchVaultContext(f.dir, f.key, searchOpts{Around: ref, K: 1})
		if err != nil || !slices.ContainsFunc(res.Matches, func(v vaultSearchItem) bool { return v.Self && v.ID == shown }) {
			t.Fatalf("--around：%v %v", res.Matches, err)
		}
		if out, err := f.cli(t, "forget", ref); !errors.Is(err, errForgetPending) || !strings.Contains(out, "id="+shown) {
			t.Fatalf("预览：%v %s", err, out)
		}
	}
	if !f.snap(t).holds(hidden) {
		t.Fatal("holds")
	}
	// 改口是照当时的编号写下的；忘掉时要说还有一条改口提到它。
	note := keptRecord(datedNote("想法变了，改成别的", "2026-12-25", []string{hidden}))
	if _, err := ingestRecords(f.dir, f.key, []record{note}, 100, true); err != nil {
		t.Fatal(err)
	}
	out, err := f.cli(t, "forget", shown, "--yes")
	if err != nil || !strings.Contains(out, note["id"][:12]) {
		t.Fatalf("没说还有一条改口提到它：%v %s", err, out)
	}
	if slices.Contains(f.texts(t), m.role+" "+m.text) {
		t.Fatal("还有一份看得见")
	}
	g, _, hidden, shown := twinVault(t)
	now := g.change(t, hidden)
	if g.snap(t).current(shown) != now {
		t.Fatal("改口没落到显示的那条上")
	}
	note = keptRecord(datedNote("又变了一次", "2026-12-26", []string{hidden})) // 直接写着没显示的编号
	if _, err := ingestRecords(g.dir, g.key, []record{note}, 100, true); err != nil {
		t.Fatal(err)
	}
	if was := replacedBy(g.dir, g.key, note["id"]); !slices.Equal(was, []string{shown}) {
		t.Fatalf("忘掉改口时，说不出哪句又算数了：%v", was)
	}
}

// 压缩、合并、换电脑还原以后，指着没显示的那个编号的改口还算数。
func TestChangeNamingTheOtherIDSurvivesCopying(t *testing.T) {
	prepare := func(t *testing.T) (*againFixture, string, string) {
		f, _, hidden, shown := twinVault(t)
		note := keptRecord(datedNote("想法变了，改成别的", "2026-12-25", []string{hidden}))
		if _, err := ingestRecords(f.dir, f.key, []record{note}, 100, true); err != nil {
			t.Fatal(err)
		}
		return f, note["id"], shown
	}
	t.Run("compact", func(t *testing.T) {
		f, note, shown := prepare(t)
		before := f.texts(t)
		if _, err := compactVaultDir(f.dir, f.key, filepath.Join(t.TempDir(), "archive"), true, maxRecords); err != nil {
			t.Fatal(err)
		}
		snap := f.snap(t)
		if snap.volCount != 1 || snap.current(snap.shown(shown)) != note || !slices.Equal(before, f.texts(t)) {
			t.Fatal("压缩后改口失效，或条数变了")
		}
	})
	t.Run("merge", func(t *testing.T) {
		f, note, shown := prepare(t)
		vols, _ := listVaultVolumes(f.dir)
		joined := filepath.Join(t.TempDir(), "vol-joined.xyze")
		rows, err := decodeVolume(vols[0], f.key)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vols[1:] {
			more, err := decodeVolume(v, f.key)
			if err != nil {
				t.Fatal(err)
			}
			if rows, err = combine(onlyNew(rows, more, nil)); err != nil {
				t.Fatal(err)
			}
		}
		raw, _ := encodeRows(rows)
		if err := seal(joined, f.key, raw); err != nil {
			t.Fatal(err)
		}
		snap, err := defaultVaultCache.snapshot(filepath.Dir(joined), f.key)
		if err != nil || snap.current(snap.shown(shown)) != note || len(snap.twins) != 1 {
			t.Fatalf("合并后改口失效，或多留了：%d 份，%v", len(snap.twins), err)
		}
	})
	t.Run("并进另一台电脑的库", func(t *testing.T) {
		f, note, shown := prepare(t)
		m := f.old[1].msgs[1]
		other := &againFixture{kind: "chatgpt", dir: filepath.Join(t.TempDir(), "vault"), key: f.key}
		other.again(t, f.old) // 那边是新版存的，编号又不一样
		res, err := ingestRecords(other.dir, other.key, f.snap(t).records(), maxRecords, false)
		if err != nil || res.Added != 5+1 { // 多出来的一段对话和那条改口
			t.Fatalf("%+v %v", res, err)
		}
		snap := other.snap(t)
		at := slices.IndexFunc(snap.order, func(id string) bool { return snap.byID[id]["text"] == m.text })
		if snap.current(snap.order[at]) != note || len(snap.twins) != 1 {
			t.Fatalf("改口没跟过来，或多留了：%d 份（%s）", len(snap.twins), shown[:8])
		}
	})
}

func decodeVolume(path string, key [32]byte) ([]record, error) {
	raw, err := openMemory(path, key)
	if err != nil {
		return nil, err
	}
	return decode(raw)
}

// 库里只有一份，来了两条一样的：一份只抵一条，另一条要存下来。
func TestOneStoredCopyAnswersForOneRow(t *testing.T) {
	at := time.Unix(1_750_000_000, 0)
	row := func(pos string, when time.Time, conv string) record {
		return withMeta(makeRecord("chatgpt", zeroSHA, pos, "user", "继续"), when, "", conv)
	}
	cases := []struct {
		name   string
		stored record
		coming []record
	}{
		{"同一段对话，都没有时间", row("old", time.Time{}, "c"), []record{row("a", time.Time{}, "c"), row("b", time.Time{}, "c")}},
		{"同一段对话，库里那份没有时间", row("old", time.Time{}, "c"), []record{row("a", at, "c"), row("b", at.Add(time.Minute), "c")}},
		{"时间对得上，都没有对话号", row("old", at, ""), []record{row("a", at, ""), row("b", at, "")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir, key := filepath.Join(t.TempDir(), "vault"), [32]byte{4}
			if _, err := ingestRecords(dir, key, []record{c.stored}, 100, false); err != nil {
				t.Fatal(err)
			}
			res, err := ingestRecords(dir, key, c.coming, 100, false)
			if st, _ := vaultStatsDir(dir, key); err != nil || res.Added != 1 || st.Total != 2 {
				t.Fatalf("%+v %v，库里 %d 条，应是 2 条", res, err, st.Total)
			}
		})
	}
}

// 脚本写的老记录也一样：一份抵一条。
func TestOneScriptRecordAnswersForOneRow(t *testing.T) {
	old := someChats(1)
	f := &againFixture{kind: "chatgpt", dir: filepath.Join(t.TempDir(), "vault"), key: [32]byte{9}}
	var rows []record
	for _, m := range old[0].msgs[:4] { // 少最后一句「继续」
		rows = append(rows, makeRecord("chatgpt", againSHA[0], "script "+m.id, m.role, m.text))
	}
	if _, err := ingestRecords(f.dir, f.key, rows, 100, false); err != nil {
		t.Fatal(err)
	}
	if j := f.again(t, old); j["added"] != 1 || j["enriched"] != 4 {
		t.Fatalf("%v", j)
	}
	f.sameOnce(t, old)
}

// 常用的长提示词开头的两段 Claude 对话：一段早删了、库里只剩没有时间的老记录，
// 另一段好好地在。再导时不能把老的那句当成后一段的重复藏起来。
func TestReusedPromptOfADeletedChatStaysItsOwn(t *testing.T) {
	prompt := "请把下面这段话翻译成英文，语气要正式一点，不要增加原文没有的意思。"
	chat := func(n int) aChat {
		c := someChats(n + 1)[n]
		c.msgs[0].text = prompt
		return c
	}
	deleted, alive := chat(0), chat(3)
	f := newAgain(t, "claude", false, []aChat{deleted})
	for range 2 { // 第一遍是新的，第二遍它已经有自己的编号
		f.again(t, []aChat{someChats(5)[4], alive})
	}
	f.sameOnce(t, []aChat{deleted, someChats(5)[4], alive})
}

// 随机对话，先由没有时间的旧版存一次，再由带时间的旧版存一次更新的，然后新版再导。
func TestRandomDoubledVaults(t *testing.T) {
	for seed := range 12 {
		r := &randomChats{Rand: rand.New(rand.NewSource(int64(seed)))}
		var chats []aChat
		for i := range 4 + r.Intn(8) {
			chats = append(chats, r.chat(int64(1_750_000_000-i*86400), 2+r.Intn(7)))
		}
		f := newAgain(t, "chatgpt", false, chats)
		export, all := r.newer(chats, 1_760_000_000)
		f.volume(t, "z-alpha6", oldRows("chatgpt", againSHA[1], export, true))
		f.again(t, export)
		f.sameOnce(t, all)
	}
}
