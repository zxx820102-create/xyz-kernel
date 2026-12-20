package atom

import (
	"testing"
)

func nfkd(s string) string {
	var out []rune
	for _, r := range s {
		out = appendNFKD(out, r)
	}
	canonicalOrder(out)
	return string(out)
}

// 全码位与随机组合符序列已在临时模块里对 golang.org/x/text/unicode/norm 逐一比过（见交件）；这里留代表性样例。
func TestNFKDKnownCases(t *testing.T) {
	for in, want := range map[string]string{
		"oﬃce": "office", "ＡＢＣ": "ABC", "é": "e\u0301", "①": "1", "㎏": "kg", "²": "2", "ǅ": "Dz\u030c",
		"한": "\u1112\u1161\u11ab", "가": "\u1100\u1161", "a\u0301\u0323": "a\u0323\u0301", "Å": "A\u030a", "ẛ̣": "s\u0323\u0307",
		"\u00a0": " ", "bob": "bob",
	} {
		if got := nfkd(in); got != want {
			t.Errorf("nfkd(%+q)=%+q want %+q", in, got, want)
		}
	}
	if nfkdEntries < 5000 || len(cccRanges) < 300 {
		t.Fatalf("tables look truncated: entries=%d ccc ranges=%d", nfkdEntries, len(cccRanges))
	}
	if combiningClass(0x301) != 230 || combiningClass(0x323) != 220 || combiningClass('a') != 0 {
		t.Fatal("combining class lookup wrong")
	}
}
