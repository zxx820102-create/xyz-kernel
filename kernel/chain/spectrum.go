package chain

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed spectrum.tsv
var spectrumTable string

var spectrumClasses, spectrumBatch = func() (classes, batch []string) {
	for _, line := range strings.Split(strings.TrimPrefix(spectrumTable, "kind\tvalue\n"), "\n") {
		kind, value, ok := strings.Cut(line, "\t")
		switch {
		case !ok:
		case kind == "class":
			classes = append(classes, value)
		case kind == "batch":
			batch = append(batch, value)
		}
	}
	return
}()

const (
	spectrumMixed        = "混合"
	spectrumConvert      = "转化"
	spectrumBatchLabel   = "批次标签"
	spectrumUnclassified = "未分类"
)

var (
	spectrumHead  = regexp.MustCompile(`[(:;]`)
	spectrumSplit = regexp.MustCompile(`[+、,/与和]`)
)

// classOf maps one head token to a transmitted class by its first word, or "".
func classOf(token string) string {
	token = trim(token)
	for _, c := range spectrumClasses {
		if strings.HasPrefix(token, c) {
			return c
		}
	}
	return ""
}

// SpectrumCategory sorts one what column. The head is the text before the first
// bracket, colon or semicolon. Nothing is dropped: whatever the vocabulary cannot
// place is 未分类, and a batch label (an origin note, not a transmitted thing) is
// 批次标签 and never counts as a class.
func SpectrumCategory(what string) string {
	what = trim(strings.Map(width, what))
	for _, b := range spectrumBatch {
		if strings.Contains(what, b) {
			return spectrumBatchLabel
		}
	}
	head := spectrumHead.Split(what, 2)[0]
	if before, after, ok := strings.Cut(head, "→"); ok {
		if classOf(before) != "" && classOf(after) != "" && !strings.Contains(after, "→") {
			return spectrumConvert
		}
		return spectrumUnclassified
	}
	seen := map[string]bool{}
	first := ""
	for _, token := range spectrumSplit.Split(head, -1) {
		c := classOf(token)
		if c == "" {
			return spectrumUnclassified
		}
		if first == "" {
			first = c
		}
		seen[c] = true
	}
	switch {
	case first == "":
		return spectrumUnclassified
	case len(seen) == 1:
		return first
	}
	return spectrumMixed
}

type BatchLabel struct {
	Key
	What string
}

type Spectrum struct {
	Query
	Total        Count
	Categories   map[string]Count
	Covered      Count // single class plus 混合: what the four-class vocabulary can place
	Unclassified map[string]int
	BatchLabels  []BatchLabel
}

// Spectrum counts the what column of every row of the chosen layer by
// transmitted class. Categories always add up to Total.Den.
func (t *Table) Spectrum(mode string) (Spectrum, error) {
	_, q, err := t.selectGraph(mode)
	if err != nil {
		return Spectrum{}, err
	}
	s := Spectrum{Query: q, Categories: map[string]Count{}, Unclassified: map[string]int{}, BatchLabels: []BatchLabel{}}
	names := append(append([]string{}, spectrumClasses...), spectrumMixed, spectrumConvert, spectrumBatchLabel, spectrumUnclassified)
	counts := map[string]int{}
	for _, r := range t.rows {
		if !r.included || (mode == "A" && r.pending) {
			continue
		}
		c := SpectrumCategory(r.fields[4])
		counts[c]++
		s.Total.Den++
		switch c {
		case spectrumUnclassified:
			s.Unclassified[r.id.Seg]++
		case spectrumBatchLabel:
			s.BatchLabels = append(s.BatchLabels, BatchLabel{r.id, r.fields[4]})
		}
		if c != spectrumUnclassified && c != spectrumBatchLabel && c != spectrumConvert {
			s.Covered.Num++
		}
	}
	s.Covered.Den = s.Total.Den
	s.Total.Num = s.Total.Den
	for _, n := range names {
		s.Categories[n] = Count{Num: counts[n], Den: s.Total.Den}.percent()
	}
	s.Total = s.Total.percent()
	s.Covered = s.Covered.percent()
	return s, nil
}
