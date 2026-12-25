package main

import (
	"fmt"
	"maps"
	"math/rand"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// 备份不按先后合进来也一样：忘掉的不回来，记回的不丢，撞了编号的两句都在。

// backup 存一份此刻的备份；take 把另一台的备份合进来。
func (f *againFixture) backup(t *testing.T) string {
	t.Helper()
	rec := iconRequest(newStudioHandler(f.dir, f.key, iconTok), http.MethodPost, "/api/backup", "{}", nil)
	if rec.Code != 200 {
		t.Fatalf("backup: %d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func (f *againFixture) take(t *testing.T, from *againFixture, backup string) string {
	t.Helper()
	shares, err := splitKey2Of3(from.key)
	if err != nil {
		t.Fatal(err)
	}
	rec := iconRequest(newStudioHandler(f.dir, f.key, iconTok), http.MethodPost, "/api/restore", backup, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/zip")
		r.Header.Set("X-Share-A", url.PathEscape(shares[0]))
		r.Header.Set("X-Share-B", url.PathEscape(shares[1]))
	})
	if rec.Code != 200 {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func (f *againFixture) note(t *testing.T, text string) string {
	t.Helper()
	rows, err := parsePastedNote([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingestRecords(f.dir, f.key, rows, 100, true); err != nil {
		t.Fatal(err)
	}
	return rows[0]["id"]
}

func (f *againFixture) drop(t *testing.T, id string) {
	t.Helper()
	if n, err := forgetRecord(f.dir, f.key, id); n != 1 || err != nil {
		t.Fatal(n, err)
	}
}

func (f *againFixture) says(t *testing.T, text string) bool {
	t.Helper()
	defaultVaultCache.invalidate(f.dir, f.key)
	return slices.ContainsFunc(f.texts(t), func(v string) bool { return strings.HasSuffix(v, " "+text) })
}

// 先合最新的备份，再合一份忘掉之前的：忘掉的不回来，之后再导聊天导出也不回来。
func TestOlderBackupDoesNotBringBackWhatWasForgottenLater(t *testing.T) {
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		chats := someChats(4)
		one := newAgain(t, kind, meta, chats)
		one.again(t, chats) // 都有了时间和对话号
		note := one.note(t, "后来忘掉的一条笔记")
		early := one.backup(t)
		first := rowOf(one.snap(t).records(), chats[1].msgs[1])
		one.drop(t, first["id"])
		middle := one.backup(t)
		one.drop(t, note)
		one.drop(t, rowOf(one.snap(t).records(), chats[2].msgs[3])["id"])
		latest := one.backup(t)
		gone := []string{chats[1].msgs[1].id, chats[2].msgs[3].id}
		for name, order := range map[string][]string{
			"最新的在前": {latest, middle, early}, "中间的在最后": {latest, early, middle}, "来回合两遍": {latest, early, latest, early},
		} {
			two := newComputer(t, kind, 2)
			for _, b := range order {
				two.take(t, one, b)
			}
			two.sameOnce(t, chats, gone...)
			before, _ := readForgetReceipts(two.dir, two.key)
			two.again(t, chats)
			two.sameOnce(t, chats, gone...)
			two.take(t, one, early)
			if after, err := readForgetReceipts(two.dir, two.key); err != nil || len(after) != len(before) {
				t.Errorf("%s：回执越积越多，%d → %d 行 %v", name, len(before), len(after), err)
			}
			// 第三台先从第二台知道了忘掉的，再碰到第一台的旧备份，也挡得住。
			three := newComputer(t, kind, 3)
			three.take(t, two, two.backup(t))
			three.take(t, one, early)
			three.sameOnce(t, chats, gone...)
		}
	})
}

// 忘掉以后本人又亲手记回：记回之后的备份说了算，早一点的备份挡不住它。
func TestTakenUpAgainWinsOverAnOlderBackup(t *testing.T) {
	const text = "想清楚了还是要记着的一句"
	one := newComputer(t, "chatgpt", 1)
	one.note(t, "别的一句")
	id := one.note(t, text)
	one.drop(t, id)
	without := one.backup(t)
	one.note(t, text)
	with := one.backup(t)
	for name, order := range map[string][]string{"先旧后新": {without, with}, "先新后旧": {with, without, with}} {
		two := newComputer(t, "chatgpt", 2)
		for _, b := range order {
			two.take(t, one, b)
		}
		if !two.says(t, text) {
			t.Errorf("%s：本人记回的没跟过来", name)
		}
		if res, err := ingestRecords(two.dir, two.key, []record{two.snap(t).byID[id]}, 100, false); err != nil || res.Blocked != 0 || res.Skipped != 1 {
			t.Errorf("%s：明明在，却说是忘掉过没带回：%+v %v", name, res, err)
		}
		three := newComputer(t, "chatgpt", 3)
		three.take(t, one, without)
		three.take(t, two, two.backup(t))
		if !three.says(t, text) {
			t.Errorf("%s：再转一台就没了", name)
		}
	}
}

// 两台都用旧版导过 Claude：同一个编号，在两台上是两段对话里的两句「继续」。
func TestClaudeVaultsWithTheSameIDsForOtherMessagesJoin(t *testing.T) {
	left, right := someChats(4)[:2], someChats(4)[2:]
	one, two := newAgain(t, "claude", true, left), newAgain(t, "claude", true, right)
	two.key = [32]byte{2}
	two.dir = newComputer(t, "claude", 2).dir
	if _, err := ingestRecords(two.dir, two.key, oldRows("claude", againSHA[1], right, true), 100, false); err != nil {
		t.Fatal(err)
	}
	m := left[1].msgs[2] // 「继续」，编号和另一台的撞
	clash := rowOf(one.snap(t).records(), m)["id"]
	if two.snap(t).byID[clash] == nil {
		t.Fatal("前提不对：两台应有同一个编号")
	}
	first := one.change(t, clash)
	second := one.change(t, first) // 改口的改口
	for round := range 3 {
		out := two.take(t, one, one.backup(t))
		if round > 0 && !strings.Contains(out, `"added":0`) {
			t.Fatalf("再合一次又多了：%s", out)
		}
		snap := two.snap(t)
		if len(snap.byID) != 20+2 {
			t.Fatalf("%d 条，应是两台的 20 句加两条改口", len(snap.byID))
		}
		here := rowOf(snap.records(), m)["id"]
		now := snap.byID[snap.current(here)]
		if here == clash || sentenceOf(now) != sentenceOf(one.snap(t).byID[second]) {
			t.Fatalf("改口没跟到换了编号的那句：%v", now)
		}
		if snap.current(clash) != clash {
			t.Fatal("改口算到了这台自己的那句头上")
		}
	}
	// 合回第一台：认得出是同一句，不多一份。
	one.take(t, two, two.backup(t))
	if n := len(one.snap(t).byID); n != 20+2 && n != 20+4 {
		t.Fatalf("合回来成了 %d 条", n)
	}
	want := textsOf(append(slices.Clone(left), right...))
	got := slices.DeleteFunc(one.texts(t), func(v string) bool { return strings.HasPrefix(v, "note ") })
	if !slices.Equal(got, want) {
		t.Fatalf("合回来：%q\n应是 %q", got, want)
	}
}

// 没有时间的老记录对不上带时间的回执：说出有几条，不装作都核对过。
func TestJoiningSaysHowManyCouldNotBeChecked(t *testing.T) {
	chats := someChats(3)
	one := newAgain(t, "chatgpt", false, chats)
	two := newComputer(t, "chatgpt", 2)
	two.again(t, someChats(4)[3:])
	if out := two.take(t, one, one.backup(t)); !strings.Contains(out, `"unsure_forgotten":0`) {
		t.Fatalf("这边什么都没忘过，没有可核对的：%s", out)
	}
	three := newComputer(t, "chatgpt", 3)
	three.again(t, someChats(4)[3:])
	three.drop(t, rowOf(three.snap(t).records(), someChats(4)[3].msgs[1])["id"])
	if out := three.take(t, one, one.backup(t)); !strings.Contains(out, `"unsure_forgotten":15`) {
		t.Fatalf("15 条没有时间的都没法核对：%s", out)
	}
}

// 几台电脑乱着来：各自导、忘、记回，拿新旧不一的备份互相合。
func TestRandomJoins(t *testing.T) {
	for seed := range 12 {
		for _, kind := range []string{"chatgpt", "claude"} {
			t.Run(fmt.Sprintf("%s %d", kind, seed), func(t *testing.T) { randomJoins(t, int64(seed), kind) })
		}
	}
}

// noteBook 是一台电脑该有的笔记，按「谁后来说的算」推出来；数字是第几步。
type noteBook struct {
	has, forgot map[string]int         // 记着的；本人在这台忘掉的
	elsewhere   map[int]map[string]int // 哪台忘掉的
}

func (b noteBook) clone() noteBook {
	c := noteBook{maps.Clone(b.has), maps.Clone(b.forgot), map[int]map[string]int{}}
	for pc, m := range b.elsewhere {
		c.elsewhere[pc] = maps.Clone(m)
	}
	return c
}

func (b noteBook) join(at, from int, other noteBook) {
	for text, saved := range other.has {
		refused := b.forgot[text] > 0
		for _, gone := range b.elsewhere {
			refused = refused || gone[text] > saved
		}
		if b.has[text] == 0 && !refused {
			b.has[text] = saved
		}
	}
	bring := other.clone().elsewhere
	bring[from] = other.forgot
	for pc, gone := range bring {
		if pc == at {
			continue
		}
		if b.elsewhere[pc] == nil {
			b.elsewhere[pc] = map[string]int{}
		}
		for text, when := range gone {
			b.elsewhere[pc][text] = max(b.elsewhere[pc][text], when)
		}
	}
}

func randomJoins(t *testing.T, seed int64, kind string) {
	r := &randomChats{Rand: rand.New(rand.NewSource(seed))}
	var all []aChat
	for i := range 6 {
		all = append(all, r.chat(int64(1_750_000_000-i*86400), 2+r.Intn(5)))
	}
	type saved struct {
		from  *againFixture
		zip   string
		knows map[string]bool // 存的时候那台知道忘掉了哪些
		at    int
		notes noteBook
	}
	books := make([]noteBook, 3)
	var pile []saved
	var pcs []*againFixture
	for i := range 3 {
		f := newComputer(t, kind, byte(i+1))
		export := slices.Clone(all[i : i+3+r.Intn(2)])
		if _, err := ingestRecords(f.dir, f.key, oldRows(kind, againSHA[i%2], export, true), 100, false); err != nil {
			t.Fatal(err)
		}
		pcs = append(pcs, f)
	}
	chatGone := map[string]bool{} // 在任何一台忘掉过的聊天
	knows := make([]map[string]bool, 3)
	for i := range knows {
		knows[i] = map[string]bool{}
		books[i] = noteBook{map[string]int{}, map[string]int{}, map[int]map[string]int{}}
	}
	for step := 1; step < 24; step++ {
		at := r.Intn(3)
		f := pcs[at]
		text := fmt.Sprintf("笔记%d", r.Intn(3))
		switch r.Intn(5) {
		case 3:
			f.note(t, text)
			if books[at].has[text] == 0 {
				books[at].has[text] = step
			}
			delete(books[at].forgot, text)
		case 4:
			if books[at].has[text] > 0 {
				rows, _ := parsePastedNote([]byte(text))
				f.drop(t, rows[0]["id"])
				delete(books[at].has, text)
				books[at].forgot[text] = step
			}
		case 0:
			var chats []record
			for _, v := range f.snap(t).records() {
				if v["role"] != "note" {
					chats = append(chats, v)
				}
			}
			slices.SortFunc(chats, func(a, b record) int { return strings.Compare(a["id"], b["id"]) })
			v := chats[r.Intn(len(chats))]
			f.drop(t, v["id"])
			name := v["conv"] + v["time"] + v["role"] + v["text"]
			chatGone[name], knows[at][name] = true, true
		case 1:
			pile = append(pile, saved{f, f.backup(t), maps.Clone(knows[at]), at, books[at].clone()})
		case 2:
			if len(pile) == 0 {
				continue
			}
			n := r.Intn(len(pile))
			if pile[n].from == f {
				continue
			}
			before := map[string]bool{}
			for _, v := range f.snap(t).records() {
				before[v["conv"]+v["time"]+v["role"]+v["text"]] = true
			}
			f.take(t, pile[n].from, pile[n].zip)
			for _, v := range f.snap(t).records() {
				if name := v["conv"] + v["time"] + v["role"] + v["text"]; knows[at][name] && !before[name] {
					t.Fatalf("这台知道忘掉过的，又合进来了：%q", v["text"])
				}
			}
			maps.Copy(knows[at], pile[n].knows)
			books[at].join(at, pile[n].at, pile[n].notes)
			for i := range 3 {
				text := fmt.Sprintf("笔记%d", i)
				if f.says(t, text) != (books[at].has[text] > 0) {
					t.Fatalf("第 %d 步，「%s」应在 %v：%+v", step, text, books[at].has[text] > 0, books[at])
				}
			}
		}
	}
	// 谁都没忘过的，一句不少、一句不重。
	last := newComputer(t, kind, 9)
	for _, f := range pcs {
		last.take(t, f, f.backup(t))
	}
	count := map[string]int{}
	for _, v := range last.snap(t).byID {
		count[v["conv"]+v["time"]+v["role"]+v["text"]]++
	}
	for i := range 3 {
		for _, v := range pcs[i].snap(t).byID {
			if name := v["conv"] + v["time"] + v["role"] + v["text"]; v["role"] != "note" && !chatGone[name] && count[name] != 1 {
				t.Fatalf("合完有 %d 份：%q", count[name], v["text"])
			}
		}
	}
}
