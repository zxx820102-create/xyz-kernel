package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// 换新电脑：从备份合进来以后，日子还是原来的，忘掉的再导一次也不回来，改口还认得。

// bring 走网页那条路：旧电脑存备份、抄份额，新电脑选文件合进来。
func (f *againFixture) bring(t *testing.T, to *againFixture) string {
	t.Helper()
	backup := iconRequest(newStudioHandler(f.dir, f.key, iconTok), http.MethodPost, "/api/backup", "{}", nil).Body.String()
	shares, err := splitKey2Of3(f.key)
	if err != nil {
		t.Fatal(err)
	}
	rec := iconRequest(newStudioHandler(to.dir, to.key, iconTok), http.MethodPost, "/api/restore", backup, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/zip")
		r.Header.Set("X-Share-A", url.PathEscape(shares[0]))
		r.Header.Set("X-Share-B", url.PathEscape(shares[2]))
	})
	if rec.Code != 200 {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func newComputer(t *testing.T, kind string, key byte) *againFixture {
	t.Helper()
	return &againFixture{kind: kind, dir: filepath.Join(t.TempDir(), "vault"), key: [32]byte{key}, meta: true}
}

func TestForgottenElsewhereStaysOutOfLaterImports(t *testing.T) {
	eachOldVault(t, func(t *testing.T, kind string, meta bool) {
		chats := someChats(6)
		one := newAgain(t, kind, meta, chats)
		one.forgetOld(t, 1, 1) // 旧版忘的，回执里只有旧编号
		one.again(t, chats)    // 新版导过一次
		r := rowOf(one.snap(t).records(), chats[3].msgs[3])
		if n, err := forgetRecord(one.dir, one.key, r["id"]); n != 1 || err != nil {
			t.Fatal(n, err)
		}
		gone := []string{chats[1].msgs[1].id, chats[3].msgs[3].id}
		want := textsOf(chats, gone...)

		two := newComputer(t, kind, 2)
		if out := one.bring(t, two); !strings.Contains(out, `"forgotten_there":true,"may_return":false`) {
			t.Fatal(out)
		}
		two.again(t, chats)
		if got := two.texts(t); !slices.Equal(got, want) {
			t.Fatalf("第二台上多了或少了：%d 条，应有 %d", len(got), len(want))
		}
		// 再合一次不越积越多；第三台从第二台来，也一样挡住。
		before, _ := readForgetReceipts(two.dir, two.key)
		one.bring(t, two)
		if after, err := readForgetReceipts(two.dir, two.key); err != nil || len(after) != len(before) {
			t.Errorf("回执从 %d 行变成 %d 行，%v", len(before), len(after), err)
		}
		three := newComputer(t, kind, 3)
		two.bring(t, three)
		three.again(t, chats)
		if got := three.texts(t); !slices.Equal(got, want) {
			t.Fatalf("第三台：%d 条，应有 %d", len(got), len(want))
		}
		// 第三台又合回第一台：第一台的回执不重复。
		three.bring(t, one)
		one.again(t, chats)
		if got := one.texts(t); !slices.Equal(got, want) {
			t.Fatalf("合回第一台：%d 条，应有 %d", len(got), len(want))
		}
	})
}

// 别的电脑忘掉的，只在导入时挡；这台本来就有的不藏，本人亲手写的照存，
// 在这台忘掉、再亲手记回，也都按这台自己的回执算。
func TestForgottenElsewhereHidesNothingHere(t *testing.T) {
	same := makeRecord("text", zeroSHA, "same", "note", "两台都有的一句")
	one, two := newComputer(t, "chatgpt", 1), newComputer(t, "chatgpt", 2)
	for _, f := range []*againFixture{one, two} {
		if _, err := ingestRecords(f.dir, f.key, []record{same}, 100, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ingestRecords(one.dir, one.key, []record{makeRecord("text", zeroSHA, "other", "note", "只有第一台有的一句")}, 100, false); err != nil {
		t.Fatal(err) // 一句都没有的库存不出备份
	}
	if n, err := forgetRecord(one.dir, one.key, same["id"]); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	one.bring(t, two)
	if got := two.texts(t); len(got) != 2 {
		t.Fatalf("这台自己的一句没了：%v", got)
	}
	if n, err := forgetRecord(two.dir, two.key, same["id"]); n != 1 || err != nil {
		t.Fatal("在这台忘掉", n, err)
	}
	if ok, err := verifyForgetReceipt(two.dir, two.key, same["id"]); !ok || err != nil {
		t.Error("这台自己的回执没写下", err)
	}
	for _, byHand := range []bool{false, true} {
		res, err := ingestRecords(two.dir, two.key, []record{same}, 100, byHand)
		if err != nil || (res.Blocked == 1) == byHand || len(two.texts(t)) != map[bool]int{true: 2, false: 1}[byHand] {
			t.Errorf("byHand=%v：%+v %v", byHand, res, err)
		}
	}
	// 第三台早先从第一台来过，带着「忘掉」；第二台本人记回了，再合过去就该在。
	three := newComputer(t, "chatgpt", 3)
	one.bring(t, three)
	two.bring(t, three)
	if got := three.texts(t); len(got) != 2 {
		t.Errorf("本人记回的没跟过来：%v", got)
	}
	// 记回以后，那台的回执还在，也没有把它再藏起来。
	defaultVaultCache.invalidate(two.dir, two.key)
	if got := two.texts(t); len(got) != 2 {
		t.Errorf("记回的又没了：%v", got)
	}
}

// 笔记没有自己的时间，只有入库那天。换电脑以后不能全变成今天；
// 本来就不知道哪天的，仍说不知道。
func TestBroughtInNotesKeepTheirDay(t *testing.T) {
	one, two := newComputer(t, "chatgpt", 1), newComputer(t, "chatgpt", 2)
	ids := map[string]string{} // 哪天 -> 编号
	for name, text := range map[string]string{
		"vol-20260403T010203Z-00000001.xyze": "四月记的羊绒围巾", "vol-20261102T040506Z-00000002.xyze": "十一月还小周三千块", "vol-0001.xyze": "很早的一句",
	} {
		r := makeRecord("text", zeroSHA, name, "note", text)
		raw, err := encodeRows([]record{r})
		if err != nil || os.MkdirAll(one.dir, 0o700) != nil || seal(filepath.Join(one.dir, name), one.key, raw) != nil {
			t.Fatal(err)
		}
		ids[strings.TrimPrefix(name, "vol-")[:4]+text[:3]] = r["id"]
	}
	// 第二台上早就有同一句：留它自己的日子。
	mine := makeRecord("text", zeroSHA, "vol-20260403T010203Z-00000001.xyze", "note", "四月记的羊绒围巾")
	raw, err := encodeRows([]record{mine})
	if err != nil || os.MkdirAll(two.dir, 0o700) != nil || seal(filepath.Join(two.dir, "vol-20260707T000000Z-00000009.xyze"), two.key, raw) != nil {
		t.Fatal(err)
	}
	one.bring(t, two)
	snap := two.snap(t)
	for id, want := range map[string]string{ids["2026四"]: "2026-07-07", ids["2026十"]: "2026-11-02", ids["0001很"]: ""} {
		at, ok := snap.timeOf(id)
		if snap.byID[id] == nil || (want == "") == ok || (ok && at.Format(time.DateOnly) != want) {
			t.Errorf("%q：%v %v，应是 %q", snap.byID[id]["text"], at, ok, want)
		}
	}
	three := newComputer(t, "chatgpt", 3)
	two.bring(t, three)
	if at, _ := three.snap(t).timeOf(ids["2026十"]); at.Format(time.DateOnly) != "2026-11-02" {
		t.Errorf("再搬一次就变了：%v", at)
	}
}

// 两台各自导过同一份聊天，编号不同。改口是照第一台的编号写的，合到第二台还要算数。
func TestChangeStillCountsOnAComputerWithOtherIDs(t *testing.T) {
	chats := someChats(3)
	one := newAgain(t, "chatgpt", true, chats) // 旧版编号
	two := newComputer(t, "chatgpt", 2)
	two.again(t, chats) // 新版编号
	m := chats[1].msgs[1]
	old := rowOf(one.snap(t).records(), m)["id"]
	now := one.change(t, old)
	here := rowOf(two.snap(t).records(), m)["id"]
	if here == old {
		t.Fatal("前提不对：两台编号应不同")
	}
	one.bring(t, two)
	if snap := two.snap(t); snap.current(here) != now {
		t.Errorf("搜到旧说法时不知道后来改了：%s", snap.current(here))
	}
	if got, want := len(two.texts(t)), len(textsOf(chats))+1; got != want {
		t.Errorf("%d 条，应有 %d", got, want)
	}
}
