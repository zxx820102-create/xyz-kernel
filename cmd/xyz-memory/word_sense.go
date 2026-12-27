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
	"unicode/utf8"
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
	senseClose  = 0.25 // below this a sentence has nothing to do with what is asked
	middleFrom  = 30   // sentences
	askedWords  = 40   // of a question; a page pasted into the box is not read to its end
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
	index   map[string]uint16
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
	if n <= 0 || pieces <= 0 || pieces > 256 || rare < 0 || rare > len(b)/2 || n+rare > 1<<16 || len(b) < pieces*senseShared*senseWide || len(b)/(1+pieces) < n {
		return nil
	}
	s := &wordSense{pieces: pieces, index: make(map[string]uint16, n+rare), inverse: make([]float32, n)}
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
		s.index[w] = uint16(i)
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
func (s *wordSense) common(word uint16) (int, float32) {
	if n := len(s.says); int(word) >= n {
		return int(binary.LittleEndian.Uint16(s.rare[2*(int(word)-n):])), 255
	}
	return int(word), float32(s.says[word])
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
func (s *wordSense) cut(text string) (words []uint16) {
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

func (s *wordSense) of(words []uint16) (senseVec, bool) {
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

// aboutOne is a sentence, taken apart once: its words, and what it is about.
type aboutOne struct {
	vec   senseVec
	words []uint16
}

// senseCache keeps the sentences of a vault from one snapshot to the next, so
// that saving one note does not mean reading everything again. It is in memory
// only and gone with the program.
type senseCache struct {
	mu      sync.Mutex
	entries map[string][]aboutOne
}

func (c *senseCache) of(s *wordSense, order []string, byID map[string]record) [][]aboutOne {
	c.mu.Lock()
	defer c.mu.Unlock()
	next, out := make(map[string][]aboutOne, len(order)), make([][]aboutOne, len(order))
	for i, id := range order {
		list, ok := c.entries[id]
		if !ok {
			for _, sentence := range sentencesIn(byID[id]["text"]) {
				if words := s.cut(sentence); len(words) > 0 {
					if v, ok := s.of(words); ok {
						list = append(list, aboutOne{v, words})
					}
				}
			}
		}
		next[id], out[i] = list, list
	}
	c.entries = next // what was forgotten is not carried on
	return out
}

func sentencesIn(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。！？!?\n；;", r) })
	return parts[:min(len(parts), sentencesOf)]
}

// senseIndex is what one vault as a whole is like: the middle of all its
// sentences, which tells nothing about any of them, and how common each word is.
type senseIndex struct {
	entries [][]aboutOne // in vault order
	middle  []float64
	off     [][]float64 // how far each sentence is from the middle
	count   int
	in      map[uint16]int // sentences a word is in
}

func (s *vaultSnapshot) aboutAll(sense *wordSense) *senseIndex {
	s.aboutOnce.Do(func() {
		x := &senseIndex{entries: s.sense.of(sense, s.order, s.byID), middle: make([]float64, sense.dims()), in: map[uint16]int{}}
		for _, list := range x.entries {
			for _, one := range list {
				x.count++
				for i, v := range one.vec {
					x.middle[i] += float64(v) / 127
				}
				for i, w := range one.words {
					if !slices.Contains(one.words[:i], w) {
						x.in[w]++
					}
				}
			}
		}
		for i := range x.middle {
			x.middle[i] /= float64(x.count) + middleFrom // a few sentences have no middle worth speaking of
		}
		x.off = make([][]float64, len(x.entries))
		for i, list := range x.entries {
			x.off[i] = make([]float64, len(list))
			for j, one := range list {
				sum := 0.0
				for k, v := range one.vec {
					d := float64(v)/127 - x.middle[k]
					sum += d * d
				}
				x.off[i][j] = max(math.Sqrt(sum), 1e-6)
			}
		}
		s.about = x
	})
	return s.about
}

// askedFor is a question, ready to be held against every sentence.
type askedFor struct {
	sense  *wordSense
	dir    []float64 // from the middle of the vault towards what is asked
	shift  float64
	words  []uint16
	weight []float64
	close  [][]float32 // by word, 2 for not looked at yet: for each word, how near the words met so far are
	all    float64
}

func (x *senseIndex) ask(s *wordSense, q string) (*askedFor, bool) {
	v, words, ok := s.query(q)
	if !ok {
		return nil, false
	}
	a := &askedFor{sense: s, dir: make([]float64, len(v))}
	sum := 0.0
	for i := range v {
		a.dir[i] = float64(v[i])/127 - x.middle[i]
		sum += a.dir[i] * a.dir[i]
	}
	n := max(math.Sqrt(sum), 1e-6)
	for i := range a.dir {
		a.dir[i] /= n
		a.shift += a.dir[i] * x.middle[i]
	}
	for i, w := range words {
		if slices.Contains(words[:i], w) || len(a.words) == askedWords {
			continue
		}
		_, says := s.common(w)
		weight := float64(says) * math.Log(1+float64(x.count)/float64(1+x.in[w]))
		if utf8.RuneCountInString(s.words[w]) == 1 {
			weight /= 2
		}
		a.words, a.weight, a.close = append(a.words, w), append(a.weight, weight), append(a.close, slices.Repeat([]float32{2}, len(s.words)))
		a.all += weight
	}
	return a, a.all > 0
}

// near is half what the sentence is about as a whole, half how well each word
// asked for is met by the word in it that comes nearest.
func (a *askedFor) near(one aboutOne, off float64) float64 {
	whole := -a.shift
	for i, v := range one.vec {
		whole += a.dir[i] * float64(v) / 127
	}
	met := 0.0
	for i, w := range a.words {
		best, close := float32(0), a.close[i]
		for _, o := range one.words {
			c := close[o]
			if c == 2 {
				c = float32(a.sense.between(w, o))
				close[o] = c
			}
			best = max(best, c)
		}
		met += a.weight[i] * float64(best)
	}
	return (whole/off + met/a.all) / 2
}

// between is how near two words are, from -1 to 1.
func (s *wordSense) between(a, b uint16) float64 {
	if a == b {
		return 1
	}
	x, y := make([]float32, s.dims()), make([]float32, s.dims())
	ca, _ := s.common(a)
	cb, _ := s.common(b)
	s.addTo(x, ca, 1)
	s.addTo(y, cb, 1)
	sum := 0.0
	for i := range x {
		sum += float64(x[i]) * float64(y[i])
	}
	return sum
}

// alike ranks the entries by how near their nearest sentence is to q.
func (s *vaultSnapshot) alike(q string, skip func(id string) bool) (ids []string) {
	sense := senses()
	if sense == nil || s.sense == nil {
		return nil
	}
	all := s.aboutAll(sense)
	want, ok := all.ask(sense, q)
	if !ok {
		return nil
	}
	score := map[string]float64{}
	for i, list := range all.entries {
		best := 0.0
		for j, one := range list {
			best = max(best, want.near(one, all.off[i][j]))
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

func (s *wordSense) query(q string) (senseVec, []uint16, bool) {
	words := s.cut(topicOf(q))
	if len(words) == 0 {
		words = s.cut(q)
	}
	v, ok := s.of(words)
	return v, words, ok
}

// reasons are the words of text that are nearest to a word of q, to be marked.
func (s *wordSense) reasons(q, text string) (out []string) {
	asked := s.cut(topicOf(q))
	for _, w := range s.cut(text) {
		word := s.words[w]
		if utf8.RuneCountInString(word) > 1 && !slices.Contains(out, word) && slices.ContainsFunc(asked, func(a uint16) bool { return s.between(a, w) >= senseMark }) {
			out = append(out, word)
		}
	}
	return out
}
