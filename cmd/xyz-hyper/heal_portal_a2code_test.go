package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// A2CODE 第 1 件：heal 门户重启后公开愿不许丢；同一句再投不许抹掉已实现标记、不许在墙上重复。

type healWall struct {
	Count  int                `json:"public_count"`
	Wishes []core.CommonsWish `json:"wishes"`
}

func healPost(t *testing.T, h http.Handler, text string, public bool) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"text": text, "public": public})
	req := httptest.NewRequest(http.MethodPost, "/api/wish", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("post %q: %d %s", text, rr.Code, rr.Body.String())
	}
}

func healWallOf(t *testing.T, h http.Handler) healWall {
	t.Helper()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/wishes", nil))
	var m healWall
	if err := json.Unmarshal(rr.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestA2CodeHealRestartKeepsPublicWishes(t *testing.T) {
	dir := t.TempDir()
	s1, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := s1.Handler()
	healPost(t, h, "希望今晚大家都睡个好觉", true)
	healPost(t, h, "希望家里人平安", true)
	healPost(t, h, "这句只给自己", false)
	before := healWallOf(t, h)
	_ = s1.sea.Close()

	s2, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.sea.Close()
	after := healWallOf(t, s2.Handler())
	t.Logf("A2CODE 重启前 public_count=%d 重启后 public_count=%d", before.Count, after.Count)
	if before.Count != 2 || after.Count != 2 || len(after.Wishes) != 2 {
		t.Fatalf("重启后公开愿应保持 2 条，实得 count=%d wishes=%d", after.Count, len(after.Wishes))
	}
	if after.Wishes[0].Description != "希望今晚大家都睡个好觉" || after.Wishes[1].Description != "希望家里人平安" {
		t.Errorf("重启后顺序应与投递顺序一致：%+v", after.Wishes)
	}
	for _, w := range after.Wishes {
		if !w.Public {
			t.Errorf("私密愿混进了公开墙：%+v", w)
		}
	}
}

func TestA2CodeHealRepostSameSentenceKeepsFulfilledAndNoDuplicate(t *testing.T) {
	dir := t.TempDir()
	s1, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := s1.Handler()
	for i := 0; i < 3; i++ {
		healPost(t, h, "希望妈妈手术顺利", true)
		if i == 0 {
			// 许愿人确认已实现（门户目前没有 HTTP 入口，直接走海的持久化接口）
			id := healWallOf(t, h).Wishes[0].ID
			if _, err := s1.sea.ConfirmFulfilledDurable(id, "visitor", "helper-a"); err != nil {
				t.Fatal(err)
			}
		}
	}
	w := healWallOf(t, h)
	t.Logf("A2CODE 同句投 3 次 public_count=%d", w.Count)
	if w.Count != 1 || len(w.Wishes) != 1 {
		t.Fatalf("同句投 3 次墙上应只有 1 条，实得 count=%d wishes=%d", w.Count, len(w.Wishes))
	}
	_ = s1.sea.Close()

	s2, err := NewHealingPortalServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.sea.Close()
	w2 := healWallOf(t, s2.Handler())
	if w2.Count != 1 {
		t.Fatalf("重启后应仍为 1 条，实得 %d", w2.Count)
	}
	if !w2.Wishes[0].Fulfilled || w2.Wishes[0].HelperID != "helper-a" {
		t.Errorf("同句再投把已实现标记抹掉了：%+v", w2.Wishes[0])
	}
}
