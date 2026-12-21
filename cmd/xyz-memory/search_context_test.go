package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func spansText(sp []searchSpan) string {
	var b strings.Builder
	for _, s := range sp {
		b.WriteString(s.T)
	}
	return b.String()
}

func spansHits(sp []searchSpan) []string {
	var hits []string
	for _, s := range sp {
		if s.H {
			hits = append(hits, s.T)
		}
	}
	return hits
}

// 命中处前后各留约 ctx 个字（按字符数，不是字节），命中处单独成段并标出。
func TestSnippetKeepsContextAroundHitCJK(t *testing.T) {
	text := strings.Repeat("前", 300) + "番茄" + strings.Repeat("后", 300)
	sp, cut := buildSnippet(text, "番茄", 50)
	if !cut {
		t.Fatal("a 600-char text cut to 50 either side must report truncation")
	}
	hits := spansHits(sp)
	if len(hits) != 1 || hits[0] != "番茄" {
		t.Fatalf("hits=%q", hits)
	}
	got := spansText(sp)
	want := "…" + strings.Repeat("前", 50) + "番茄" + strings.Repeat("后", 50) + "…"
	if got != want {
		t.Fatalf("window=%q want %q", got, want)
	}
}

func TestSnippetEnglishCaseInsensitiveKeepsOriginalCase(t *testing.T) {
	sp, _ := buildSnippet("Watering the Tomato plants twice a day", "tomato", 10)
	if h := spansHits(sp); len(h) != 1 || h[0] != "Tomato" {
		t.Fatalf("hits=%q", h)
	}
}

func TestSnippetEdgesHaveNoDanglingEllipsis(t *testing.T) {
	sp, cut := buildSnippet("番茄在开头"+strings.Repeat("字", 100), "番茄", 5)
	if got := spansText(sp); !strings.HasPrefix(got, "番茄") || !strings.HasSuffix(got, "…") || !cut {
		t.Fatalf("head hit: %q", got)
	}
	sp, _ = buildSnippet(strings.Repeat("字", 100)+"在结尾番茄", "番茄", 5)
	if got := spansText(sp); !strings.HasSuffix(got, "番茄") || !strings.HasPrefix(got, "…") {
		t.Fatalf("tail hit: %q", got)
	}
}

func TestSnippetShortTextIsWholeAndNotTruncated(t *testing.T) {
	sp, cut := buildSnippet("一句短话，有番茄。", "番茄", 200)
	if cut || spansText(sp) != "一句短话，有番茄。" {
		t.Fatalf("cut=%v %q", cut, spansText(sp))
	}
}

func TestSnippetContextZeroIsFullText(t *testing.T) {
	text := strings.Repeat("a", 1000) + "NEEDLE" + strings.Repeat("b", 1000)
	sp, cut := buildSnippet(text, "needle", 0)
	if cut || spansText(sp) != text || len(spansHits(sp)) != 1 {
		t.Fatalf("cut=%v len=%d hits=%v", cut, len(spansText(sp)), spansHits(sp))
	}
}

// 搜"搜索"能命中正文里的 search（中英概念组），高亮的是正文里真有的那个词。
func TestSnippetHighlightsConceptExpansion(t *testing.T) {
	sp, _ := buildSnippet("we added Search to the vault last week", "检索", 40)
	if h := spansHits(sp); len(h) != 1 || h[0] != "Search" {
		t.Fatalf("hits=%q", h)
	}
}

// 多个词没有连在一起出现时，各自标出。
func TestSnippetMarksEachQueryWord(t *testing.T) {
	sp, _ := buildSnippet("给阳台的番茄浇水，早晚各一次", "番茄 浇水", 30)
	h := spansHits(sp)
	if len(h) != 2 || h[0] != "番茄" || h[1] != "浇水" {
		t.Fatalf("hits=%q", h)
	}
}

// 两处命中相隔很远时，窗口选命中更密的那一处，而不是死盯第一处。
func TestSnippetPrefersDenserWindow(t *testing.T) {
	text := "番茄" + strings.Repeat("甲", 400) + "番茄" + "乙" + "浇水" + "丙" + "番茄"
	sp, _ := buildSnippet(text, "番茄 浇水", 20)
	if n := len(spansHits(sp)); n != 3 {
		t.Fatalf("want the dense cluster (3 hits), got %d: %q", n, spansText(sp))
	}
}

// 小写化后字数会变的字（İ 等）不能把位置错开：按字符逐个小写，一一对应。
func TestSnippetRuneAlignmentSurvivesSpecialCase(t *testing.T) {
	sp, _ := buildSnippet("İstanbul 的 tomato 市场", "tomato", 5)
	if h := spansHits(sp); len(h) != 1 || h[0] != "tomato" {
		t.Fatalf("hits=%q", h)
	}
	if !utf8.ValidString(spansText(sp)) {
		t.Fatal("window cut a character in half")
	}
}

func TestSnippetNoHitShowsHeadWithoutHighlight(t *testing.T) {
	sp, cut := buildSnippet(strings.Repeat("字", 500), "", 30)
	if len(spansHits(sp)) != 0 || !cut || utf8.RuneCountInString(spansText(sp)) > 62 {
		t.Fatalf("hits=%v cut=%v len=%d", spansHits(sp), cut, utf8.RuneCountInString(spansText(sp)))
	}
}

// 具名回归：一个字的词在长文里命中几十万次，也要在毫秒级出片段（Studio 搜索时握着全局锁，慢了整个 Studio 都卡）。
func TestSnippetManyHitsStaysFast(t *testing.T) {
	done := make(chan []searchSpan, 1)
	go func() {
		sp, _ := buildSnippet(strings.Repeat("番", 200000), "番", 200)
		done <- sp
	}()
	select {
	case sp := <-done:
		if len(spansHits(sp)) != 401 {
			t.Fatalf("window should hold 401 one-character hits, got %d", len(spansHits(sp)))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("buildSnippet is quadratic in the number of hits: no answer within 5s on a 200000-character note")
	}
}

func TestVolumeTimeFromName(t *testing.T) {
	got, ok := volumeTime("vol-20261220T182336Z-19027864.xyze")
	if !ok || !got.Equal(time.Date(2026, 12, 20, 18, 23, 36, 0, time.UTC)) {
		t.Fatalf("%v %v", got, ok)
	}
	got, ok = volumeTime("vol-20261220T182336Z-19027864-123456789.xyze")
	if !ok || got.Second() != 36 {
		t.Fatalf("collision-suffixed name: %v %v", got, ok)
	}
	for _, old := range []string{"vol-0001.xyze", "vol-0002.xyze", "vol-99999999T999999Z-aa.xyze", "forget-receipts.xyze"} {
		if _, ok := volumeTime(old); ok {
			t.Fatalf("%s must have no time", old)
		}
	}
}

// 旧库（alpha.2/3 的卷名里没有时间）：快照里这些记录"时间不明"，但顺序仍然确定。
func TestSnapshotOrderAndTimeOnOldFixtures(t *testing.T) {
	for _, name := range compatFixtures {
		t.Run(name, func(t *testing.T) {
			dir, key, _ := stageCompatFixture(t, name)
			snap, err := defaultVaultCache.snapshot(dir, key)
			if err != nil {
				t.Fatal(err)
			}
			if len(snap.order) != len(snap.byID) {
				t.Fatalf("order has %d ids, vault has %d", len(snap.order), len(snap.byID))
			}
			for i, id := range snap.order {
				if snap.seq[id] != i {
					t.Fatalf("seq[%s]=%d want %d", id[:8], snap.seq[id], i)
				}
				_, dated := volumeTime(snap.volOf[id])
				_, has := snap.timeOf(id)
				if dated != has {
					t.Fatalf("timeOf disagrees with the volume name for %s", snap.volOf[id])
				}
				if name == "alpha2" || name == "alpha3" {
					if has {
						t.Fatalf("%s volumes carry no time, got one", name)
					}
				} else if !has {
					t.Fatalf("%s volumes carry a time in the name", name)
				}
			}
		})
	}
}
