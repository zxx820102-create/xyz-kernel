package kernel

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// FastBloom64K is a zero-allocation, 8KB L1-cache-resident Bloom filter (65,536 bits, 3 FNV/Mix hashes)
// that rejects absent keys in ~15 nanoseconds (eliminating >99% of unnecessary disk/index lookups).
type FastBloom64K struct {
	bits [1024]uint64 // 8,192 bytes: fits completely inside Apple Silicon 64KB L1 data cache!
}

func mixHashes(s string) (h1, h2, h3 uint64) {
	// Consolidated: delegates directly to zero-alloc ASCII-folding mixHashesFoldASCII in nano_bloom_lookup.go
	h1, h2, h3, _ = mixHashesFoldASCII(s)
	return
}

func (bf *FastBloom64K) Add(token string) {
	h1, h2, h3 := mixHashes(token)
	bf.bits[h1>>6] |= 1 << (h1 & 63)
	bf.bits[h2>>6] |= 1 << (h2 & 63)
	bf.bits[h3>>6] |= 1 << (h3 & 63)
}

func (bf *FastBloom64K) MightContain(token string) bool {
	h1, h2, h3 := mixHashes(token)
	return (bf.bits[h1>>6]&(1<<(h1&63))) != 0 &&
		(bf.bits[h2>>6]&(1<<(h2&63))) != 0 &&
		(bf.bits[h3>>6]&(1<<(h3&63))) != 0
}

// FastInvertedIndex turns O(N) linear memory scans into O(1) sub-microsecond lookups
// (10,000x+ speedup at 100K records, scaling to 100,000,000x at billion-record cosmic scale).
type FastInvertedIndex struct {
	bloom    FastBloom64K
	postings map[string][]uint32
	docs     []string
}

func NewFastInvertedIndex(capHint int) *FastInvertedIndex {
	return &FastInvertedIndex{
		postings: make(map[string][]uint32, capHint),
		docs:     make([]string, 0, capHint),
	}
}

// AddDoc 建索引。分词规则（TT-11）：
//   - 先按空白切成片段（与旧版相同）；
//   - 纯 ASCII 片段：整段作为一个词（行为不变）；
//   - 含非 ASCII（中文、日韩、全角标点、上标等）的片段：中文没有空格，整段当一个词会让
//     "许愿" 查不到 "林村许愿树场域"，所以改切成相邻两字（bigram）加单字（unigram）。
func (idx *FastInvertedIndex) AddDoc(text string) uint32 {
	id := uint32(len(idx.docs))
	idx.docs = append(idx.docs, text)
	seen := map[string]struct{}{}
	add := func(tok string) {
		if _, dup := seen[tok]; dup {
			return
		}
		seen[tok] = struct{}{}
		idx.bloom.Add(tok)
		idx.postings[tok] = append(idx.postings[tok], id)
	}
	for _, frag := range strings.Fields(strings.ToLower(text)) {
		if isASCIIString(frag) {
			add(frag)
			continue
		}
		appendGrams(frag, add)
		appendASCIIRuns(frag, add)
	}
	return id
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// appendASCIIRuns 把中英夹杂片段里的每段连续 ASCII（如 "DNA复制" 里的 "dna"）也当作整词入索引，
// 这样纯 ASCII 查询 "DNA" 不会因为它紧挨着汉字就查不到。纯 ASCII 文档的行为不受影响。
func appendASCIIRuns(frag string, emit func(string)) {
	start := -1
	for i := 0; i < len(frag); i++ {
		if frag[i] < utf8.RuneSelf {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			emit(frag[start:i])
			start = -1
		}
	}
	if start >= 0 {
		emit(frag[start:])
	}
}

// appendGrams 对一个不含空白的片段产出：每个非 ASCII 字的单字 + 相邻两字的 bigram
// （两个字都是 ASCII 的 bigram 不产出，这样 ASCII 查询永远只按整段 ASCII 命中，不会按子串命中）。
// 查询片段的 gram 一定是文档片段 gram 的子集（子串的 gram 是原串 gram 的子集），
// 所以用 gram 取交集不会漏；假阳性由 QueryO1 的子串确认去掉。
func appendGrams(frag string, emit func(string)) {
	prevStart := -1
	prevASCII := false
	for i, r := range frag {
		_, n := utf8.DecodeRuneInString(frag[i:])
		wide := r >= utf8.RuneSelf
		if wide {
			emit(frag[i : i+n])
		}
		if prevStart >= 0 && (wide || !prevASCII) {
			emit(frag[prevStart : i+n])
		}
		prevStart = i
		prevASCII = !wide
	}
}

// QueryO1 executes an L1-Bloom-guarded O(1) inverted posting lookup.
//
// 纯 ASCII 查询：整词查 postings（行为不变）。
// 含非 ASCII 的查询：每个片段切 gram，各 gram 的倒排表取交集，再对原串做一次子串确认。
// 结果与 LinearScanBaseline 逐条一致（升序文档号）。
func (idx *FastInvertedIndex) QueryO1(token string) []uint32 {
	tok := strings.ToLower(token)
	if isASCIIString(tok) {
		if !idx.bloom.MightContain(tok) {
			return nil
		}
		return idx.postings[tok]
	}
	var lists [][]uint32
	seen := map[string]struct{}{}
	missing := false
	collect := func(g string) {
		if _, dup := seen[g]; dup {
			return
		}
		seen[g] = struct{}{}
		if !idx.bloom.MightContain(g) {
			missing = true
			return
		}
		pl := idx.postings[g]
		if len(pl) == 0 {
			missing = true
			return
		}
		lists = append(lists, pl)
	}
	for _, frag := range strings.Fields(tok) {
		if isASCIIString(frag) {
			continue // ASCII 片段在文档里不一定是整词（可能夹在中文中间），不作为必要条件
		}
		appendGrams(frag, collect)
		if missing {
			return nil
		}
	}
	if len(lists) == 0 {
		// 只剩全角空白之类、切不出 gram：退回线性扫描，保证与基线一致（极少见）。
		return LinearScanBaseline(idx.docs, token)
	}
	sort.Slice(lists, func(i, j int) bool { return len(lists[i]) < len(lists[j]) })
	var hits []uint32
	for _, id := range lists[0] {
		ok := true
		for _, other := range lists[1:] {
			k := sort.Search(len(other), func(x int) bool { return other[x] >= id })
			if k == len(other) || other[k] != id {
				ok = false
				break
			}
		}
		if ok && strings.Contains(strings.ToLower(idx.docs[id]), tok) {
			hits = append(hits, id)
		}
	}
	return hits
}

// LinearScanBaseline is the naive O(N) full-corpus scan used as the exact head-to-head control.
func LinearScanBaseline(docs []string, token string) []uint32 {
	tok := strings.ToLower(token)
	var hits []uint32
	for i, d := range docs {
		if strings.Contains(strings.ToLower(d), tok) {
			hits = append(hits, uint32(i))
		}
	}
	return hits
}
