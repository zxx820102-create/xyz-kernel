package kernel

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

// P2PLIM：同伴同步与 /api/wish 共用 ValidateWarmWish；同步一次新收的愿数有上限。
func TestValidateWarmWishIsTheOnlyDoor(t *testing.T) {
	cases := []struct {
		name, text string
		want       error
	}{
		{"", "一句正常的愿", nil},
		{"朋友", "第一行\n第二行\t缩进", nil},
		{"", "   ", healingErrEmpty()},
		{"", strings.Repeat("愿", 2001), healing.ErrTooLong}, // /api/wish 实际先撞 500 字线，2000 是兜底
		{"", strings.Repeat("愿", healing.MaxWishRunes+1), healing.ErrTooLong},
		{"", strings.Repeat("愿", healing.MaxWishRunes), nil},
		{"", "含\x00空字符", ErrBadChar},
		{"", "含\x1b[0m转义", ErrBadChar},
		{"", "含‮倒排", ErrBadChar},
		{"带\x07的名", "正常", ErrBadChar},
		{strings.Repeat("名", MaxNameRunes+1), "正常", ErrTooLong},
	}
	for _, c := range cases {
		err := ValidateWarmWish(c.name, c.text)
		if c.want == nil && err != nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("ValidateWarmWish(%q,%.12q) = %v，想要 %v", c.name, c.text, err, c.want)
		}
	}
	n, err := OpenP2PCareNode(t.TempDir(), "我")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.PostWarmWish("", "含\x00空字符"); !errors.Is(err, ErrBadChar) {
		t.Fatalf("PostWarmWish 应与同步同一道校验，得到 %v", err)
	}
}

func healingErrEmpty() error { return healing.ErrEmpty }

func TestMergeRemoteStateCheckedCountsAndCaps(t *testing.T) {
	n, err := OpenP2PCareNode(t.TempDir(), "我")
	if err != nil {
		t.Fatal(err)
	}
	remote := CareNodeState{NodeID: "peer", Wishes: map[string]CareWish{}}
	total := MaxSyncNewWishes + 50
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("w%05d", i)
		remote.Wishes[id] = CareWish{ID: id, AuthorID: "p", AuthorName: "p", Text: "ok", Status: "open", Clock: 1}
	}
	remote.Wishes["bad"] = CareWish{ID: "bad", AuthorID: "p", Text: strings.Repeat("a", 2001), Status: "open", Clock: 1}
	changed, rejected := n.MergeRemoteStateChecked(remote)
	if changed != MaxSyncNewWishes || rejected != 51 {
		t.Fatalf("changed=%d rejected=%d，想要 %d 与 51", changed, rejected, MaxSyncNewWishes)
	}
	// 下一次同步补上剩下的（排序取，确定性），坏愿仍被拒。
	changed, rejected = n.MergeRemoteStateChecked(remote)
	if changed != 50 || rejected != 1 {
		t.Fatalf("第二次 changed=%d rejected=%d，想要 50 与 1", changed, rejected)
	}
	if snap, _ := n.Snapshot(); func() bool { _, ok := snap.Wishes["bad"]; return ok }() {
		t.Fatal("坏愿不该进库")
	}
}
