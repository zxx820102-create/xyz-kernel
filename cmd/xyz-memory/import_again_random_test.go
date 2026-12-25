package main

import (
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"testing"
)

// randomChats 造随机的对话：人的话一半是短句（到处重复），AI 的话都长。
type randomChats struct {
	*rand.Rand
	made int
}

func (r *randomChats) chat(at int64, n int) aChat {
	r.made++
	c := aChat{id: fmt.Sprintf("chat-%04d", r.made), title: fmt.Sprintf("对话%d", r.made)}
	c.msgs = r.more(c, at, n)
	return c
}

func (r *randomChats) more(c aChat, at int64, n int) []aMsg {
	out := slices.Clone(c.msgs)
	for range n {
		role, text := "user", []string{"你好", "好的", "继续", "谢谢"}[r.Intn(4)]
		if len(out)%2 == 1 {
			role = "assistant"
		}
		if role == "assistant" || r.Intn(2) == 0 {
			text = fmt.Sprintf("%s 第%d句，这句话写得足够长，不会和别的对话里的话恰好一样。", c.id, len(out))
		}
		at += int64(1 + r.Intn(500))
		out = append(out, aMsg{fmt.Sprintf("%08x-0000-4000-8000-%012x", r.Uint32(), r.Int63n(1<<40)), role, text, at})
	}
	return out
}

// newer 是过一阵再导的样子：有的删了，有的续写了排到前面，前面多出新的。
func (r *randomChats) newer(chats []aChat, at int64) (export, all []aChat) {
	var top, rest []aChat
	for _, c := range chats {
		switch r.Intn(7) {
		case 0: // 平台上删了，库里还在
			all = append(all, c)
		case 1:
			c.msgs = r.more(c, at+int64(r.Intn(100000)), 1+r.Intn(4))
			top = append(top, c)
		default:
			rest = append(rest, c)
		}
	}
	for range 1 + r.Intn(3) {
		top = append(top, r.chat(at+int64(r.Intn(100000)), 2+r.Intn(4)))
	}
	export = append(top, rest...)
	return export, append(all, export...)
}

func randomAgain(t *testing.T, seed int64, kind string, meta bool) {
	r := &randomChats{Rand: rand.New(rand.NewSource(seed))}
	var chats []aChat
	for i := range 4 + r.Intn(8) {
		chats = append(chats, r.chat(int64(1_750_000_000-i*86400), 2+r.Intn(7)))
	}
	f := newAgain(t, kind, meta, chats)
	gone := map[string]bool{}
	for ci, c := range chats[1:] {
		whole := r.Intn(12) == 0
		for mi, m := range c.msgs {
			if whole || r.Intn(15) == 0 {
				f.forgetOld(t, ci+1, mi)
				gone[m.id] = true
			}
		}
	}
	export, all := r.newer(chats, 1_760_000_000)
	f.again(t, export)
	f.sameOnce(t, all, slices.Collect(maps.Keys(gone))...)

	// 换成新版来忘，再导一份更新的。
	snap, err := defaultVaultCache.snapshot(f.dir, f.key)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range export {
		for _, m := range c.msgs {
			if gone[m.id] || r.Intn(10) != 0 {
				continue
			}
			for id, v := range snap.byID {
				if v["conv"] == c.id && v["text"] == m.text && !gone[m.id] && v["time"] == againTime(m) {
					if _, err := forgetRecord(f.dir, f.key, id); err != nil {
						t.Fatal(err)
					}
					gone[m.id] = true
				}
			}
		}
	}
	export, latest := r.newer(export, 1_770_000_000)
	for _, c := range all { // 上一轮就只在库里的，还在
		if !slices.ContainsFunc(latest, func(v aChat) bool { return v.id == c.id }) {
			latest = append(latest, c)
		}
	}
	f.again(t, export)
	f.sameOnce(t, latest, slices.Collect(maps.Keys(gone))...)
}
