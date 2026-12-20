package atom

import (
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

type cccRange struct {
	lo, hi rune
	ccc    uint8
}

var (
	nfkdOnce sync.Once
	nfkdMap  map[rune][]rune
)

func loadNFKD() {
	nfkdMap = make(map[rune][]rune, nfkdEntries)
	for _, e := range strings.Split(nfkdData, "\x00") {
		if e == "" {
			continue
		}
		k, n := utf8.DecodeRuneInString(e)
		nfkdMap[k] = []rune(e[n:])
	}
}

// Hangul syllable constants (Unicode §3.12).
const (
	hangulSBase, hangulLBase, hangulVBase, hangulTBase = 0xAC00, 0x1100, 0x1161, 0x11A7
	hangulVCount, hangulTCount, hangulSCount           = 21, 28, 11172
)

// appendNFKD appends the full compatibility decomposition of r.
func appendNFKD(dst []rune, r rune) []rune {
	if s := r - hangulSBase; s >= 0 && s < hangulSCount {
		l, v, t := s/(hangulVCount*hangulTCount), (s%(hangulVCount*hangulTCount))/hangulTCount, s%hangulTCount
		dst = append(dst, hangulLBase+l, hangulVBase+v)
		if t != 0 {
			dst = append(dst, hangulTBase+t)
		}
		return dst
	}
	nfkdOnce.Do(loadNFKD)
	if d, ok := nfkdMap[r]; ok {
		return append(dst, d...)
	}
	return append(dst, r)
}

func combiningClass(r rune) uint8 {
	i := sort.Search(len(cccRanges), func(i int) bool { return cccRanges[i].hi >= r })
	if i < len(cccRanges) && cccRanges[i].lo <= r {
		return cccRanges[i].ccc
	}
	return 0
}

// canonicalOrder applies the Canonical Ordering Algorithm: stable sort of each run of non-starters by ccc.
func canonicalOrder(rs []rune) {
	for i := 0; i < len(rs); {
		if combiningClass(rs[i]) == 0 {
			i++
			continue
		}
		j := i
		for j < len(rs) && combiningClass(rs[j]) != 0 {
			j++
		}
		run := rs[i:j]
		sort.SliceStable(run, func(a, b int) bool { return combiningClass(run[a]) < combiningClass(run[b]) })
		i = j
	}
}
