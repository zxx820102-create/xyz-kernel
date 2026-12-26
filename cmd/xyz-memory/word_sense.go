package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// word_vectors.bin places the common Chinese words in a space where words that
// mean nearly the same lie close together, and for each rarer one names the
// common word it comes nearest to (芫荽: 香菜). It was computed
// elsewhere from a large public corpus; see scripts/build_word_vectors.py for
// how, and NOTICE for whose work it is. Reading it needs no network and tells
// nobody what is looked for.
//
//go:embed word_vectors.bin
var wordVectorsFile []byte

const (
	senseMagic  = "XYZWV2\n"
	senseClose  = 0.30 // below this two sentences have nothing to do with each other
	senseMark   = 0.45 // from here on a word is shown as the reason
	senseWord   = 4    // characters of the longest word
	sentencesOf = 60   // of one entry; the rest of a very long one is not looked at
)

// Each vector is put together from pieces of four numbers, and there are only
// 256 different ones for each place.
const senseWide, senseShared = 4, 256

type wordSense struct {
	pieces  int
	words   []string // the rare ones last
	rare    []byte   // uint16 each: the word it stands for
	index   map[string]int
	shared  []byte    // pieces * 256 * 4 int8
	says    []byte    // how much a word says: 吉他 much, 现在 little
	which   []byte    // pieces bytes per word
	inverse []float32 // 1 / length of each vector
}

var senses = sync.OnceValue(func() *wordSense { return readWordVectors(wordVectorsFile) })

// readWordVectors returns nil for a file it does not understand: then only the
// words themselves and near_words.txt are used.
func readWordVectors(b []byte) *wordSense {
	if len(b) < len(senseMagic)+12 || string(b[:len(senseMagic)]) != senseMagic {
		return nil
	}
	b = b[len(senseMagic):]
	n, pieces := int(binary.LittleEndian.Uint32(b)), int(binary.LittleEndian.Uint32(b[4:]))
	rare := int(binary.LittleEndian.Uint32(b[8:]))
	b = b[12:]
	if n <= 0 || pieces <= 0 || pieces > 256 || rare < 0 || rare > len(b)/2 || len(b) < pieces*senseShared*senseWide || len(b)/(1+pieces) < n {
		return nil
	}
	s := &wordSense{pieces: pieces, index: make(map[string]int, n+rare), inverse: make([]float32, n)}
	for _, part := range []struct {
		to   *[]byte
		size int
	}{{&s.shared, pieces * senseShared * senseWide}, {&s.says, n}, {&s.which, n * pieces}, {&s.rare, 2 * rare}} {
		if len(b) < part.size {
			return nil
		}
		*part.to, b = b[:part.size], b[part.size:]
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	words, err := io.ReadAll(io.LimitReader(z, int64(n+rare)*(3*senseWord+1)))
	if s.words = strings.Split(string(words), "\n"); err != nil || len(s.words) != n+rare {
		return nil
	}
	for i := range rare {
		if int(binary.LittleEndian.Uint16(s.rare[2*i:])) >= n {
			return nil
		}
	}
	v := make([]float32, s.dims())
	for i, w := range s.words {
		s.index[w] = i
		if i >= n {
			continue
		}
		s.inverse[i] = 1
		clear(v)
		s.addTo(v, i, 1)
		s.inverse[i] = float32(1 / max(length(v), 1))
	}
	return s
}

func (s *wordSense) dims() int { return s.pieces * senseWide }

func length(v []float32) float64 {
	sum := 0.0
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

// common is the word whose vector is used for word, and how much word says.
func (s *wordSense) common(word int) (int, float32) {
	if n := len(s.says); word >= n {
		return int(binary.LittleEndian.Uint16(s.rare[2*(word-n):])), 255
	}
	return word, float32(s.says[word])
}

func (s *wordSense) addTo(v []float32, word int, weight float32) {
	weight *= s.inverse[word]
	for i, which := range s.which[word*s.pieces : (word+1)*s.pieces] {
		at := (i*senseShared + int(which)) * senseWide
		for j, x := range s.shared[at : at+senseWide] {
			v[i*senseWide+j] += weight * float32(int8(x))
		}
	}
}

// cut splits the Han part of a text into known words, longest first.
func (s *wordSense) cut(text string) (words []int) {
	r := []rune(text)
	for i := 0; i < len(r); {
		step := 1
		if unicode.Is(unicode.Han, r[i]) {
			for n := min(senseWord, len(r)-i); n > 0; n-- {
				if w, ok := s.index[string(r[i:i+n])]; ok {
					words, step = append(words, w), n
					break
				}
			}
		}
		i += step
	}
	return words
}

// senseVec is what a sentence is about: its words' vectors added up, each by how
// much it says, at length one. Kept in a byte per number, for big vaults.
type senseVec []int8

func (s *wordSense) of(words []int) (senseVec, bool) {
	v := make([]float32, s.dims())
	for _, w := range words {
		word, says := s.common(w)
		s.addTo(v, word, says)
	}
	n := length(v)
	if n == 0 {
		return nil, false
	}
	out := make(senseVec, len(v))
	for i, x := range v {
		out[i] = int8(math.Round(float64(x) * 127 / n))
	}
	return out, true
}

func (a senseVec) near(b senseVec) float64 {
	sum := 0
	for i, x := range a {
		sum += int(x) * int(b[i])
	}
	return float64(sum) / (127 * 127)
}

// senseCache keeps the sentences of a vault from one snapshot to the next, so
// that saving one note does not mean reading everything again. It is in memory
// only and gone with the program.
type senseCache struct {
	mu      sync.Mutex
	entries map[string][]senseVec
}

func (c *senseCache) of(s *wordSense, order []string, byID map[string]record) [][]senseVec {
	c.mu.Lock()
	defer c.mu.Unlock()
	next, out := make(map[string][]senseVec, len(order)), make([][]senseVec, len(order))
	for i, id := range order {
		vecs, ok := c.entries[id]
		if !ok {
			for _, sentence := range sentencesIn(byID[id]["text"]) {
				if v, ok := s.of(s.cut(sentence)); ok {
					vecs = append(vecs, v)
				}
			}
		}
		next[id], out[i] = vecs, vecs
	}
	c.entries = next // what was forgotten is not carried on
	return out
}

func sentencesIn(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。！？!?\n；;", r) })
	return parts[:min(len(parts), sentencesOf)]
}

// alike ranks the entries by how near their nearest sentence is to q.
func (s *vaultSnapshot) alike(q string, skip func(id string) bool) (ids []string) {
	sense := senses()
	if sense == nil || s.sense == nil {
		return nil
	}
	want, ok := sense.query(q)
	if !ok {
		return nil
	}
	score := map[string]float64{}
	for i, vecs := range s.sense.of(sense, s.order, s.byID) {
		best := 0.0
		for _, v := range vecs {
			best = max(best, want.near(v))
		}
		if id := s.order[i]; best >= senseClose && !skip(id) {
			score[id] = best
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		if s.hitBefore(score[a], a, score[b], b) {
			return -1
		}
		return 1
	})
	return ids
}

func (s *wordSense) query(q string) (senseVec, bool) {
	words := s.cut(topicOf(q))
	if len(words) == 0 {
		words = s.cut(q)
	}
	return s.of(words)
}

// reasons are the words of text that are nearest to a word of q, to be marked.
func (s *wordSense) reasons(q, text string) (out []string) {
	asked := s.cut(topicOf(q))
	for _, w := range s.cut(text) {
		v, _ := s.of([]int{w})
		if len([]rune(s.words[w])) > 1 && !slices.Contains(out, s.words[w]) && slices.ContainsFunc(asked, func(a int) bool {
			u, ok := s.of([]int{a})
			return ok && v != nil && u.near(v) >= senseMark
		}) {
			out = append(out, s.words[w])
		}
	}
	return out
}
