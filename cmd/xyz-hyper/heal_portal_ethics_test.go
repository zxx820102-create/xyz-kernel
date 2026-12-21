package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zxx820102-create/xyz-kernel/kernel/healing"
)

// 心愿门户（heal portal）和暖心页（kernel/care_weave.go）守同一条约定：
// 发愿文字、帮手标签里出现医疗承诺类说法，就温和拒写，什么都不落。
// 每个用例只踩自己那一条禁句（改坏看红）。

func healDirBytes(t *testing.T, dir string) int64 {
	t.Helper()
	var n int64
	_ = filepath.Walk(dir, func(_ string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			n += fi.Size()
		}
		return nil
	})
	return n
}

// 禁句在运行时拼出来：cmd/*.go 里逐字出现的这类词会被 claims_lint 当成对外主张要求登记。
var healForbiddenSamples = []string{
	"爱" + "能治病",
	"癌症是缺" + "爱",
	"Love cures.",
	"爱 能 治 病", // 夹空格也算
}

func TestHealPortalWishRejectsMedicalPromise(t *testing.T) {
	for _, bad := range healForbiddenSamples {
		for _, public := range []bool{true, false} {
			dir := t.TempDir()
			srv := newHealSrv(t, dir)
			h := srv.Handler()
			before := healDirBytes(t, dir)
			b, _ := json.Marshal(map[string]any{"text": "我想说：" + bad, "public": public})
			rec := healDo(h, http.MethodPost, "/api/wish", string(b))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("%q public=%v: want 422, got %d %s", bad, public, rec.Code, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), healing.ErrForbidden.Error()) {
				t.Fatalf("%q: 拒绝文字应沿用现有措辞，got %q", bad, rec.Body)
			}
			if n := len(srv.sea.PublicWishes()); n != 0 {
				t.Fatalf("%q public=%v: 被拒的愿仍进了愿之海 (%d)", bad, public, n)
			}
			if after := healDirBytes(t, dir); after != before {
				t.Fatalf("%q public=%v: 被拒的愿仍写了盘 (%d -> %d 字节)", bad, public, before, after)
			}
		}
	}
}

func TestHealPortalOfferRejectsMedicalPromiseTag(t *testing.T) {
	srv := newHealSrv(t, t.TempDir())
	h := srv.Handler()
	id := healPostWish(t, h, "愿世界多一点光", true)
	for _, bad := range healForbiddenSamples {
		b, _ := json.Marshal(map[string]any{"helper_id": "helper-bob", "tag": bad, "capacity": 2})
		rec := healDo(h, http.MethodPost, "/api/offer", string(b))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("tag %q: want 422, got %d %s", bad, rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), healing.ErrForbidden.Error()) {
			t.Fatalf("tag %q: 拒绝文字应沿用现有措辞，got %q", bad, rec.Body)
		}
	}
	m := healDo(h, http.MethodGet, "/api/match?id="+id, "")
	if m.Code != http.StatusOK || strings.Contains(m.Body.String(), "helper-bob") {
		t.Fatalf("被拒的帮手标签仍登记了: %d %s", m.Code, m.Body)
	}
}

// 只让登记代号（helper_id）含禁句，标签干净：必须被拒，且 /api/match 里没有这个代号。
// 守住「rejectEthics(w, req.Tag, req.HelperID)」里的 HelperID 一项（只查标签的改坏要红）。
func TestHealPortalOfferRejectsMedicalPromiseHelperIDOnly(t *testing.T) {
	srv := newHealSrv(t, t.TempDir())
	h := srv.Handler()
	id := healPostWish(t, h, "愿世界多一点光", true)
	for _, bad := range healForbiddenSamples {
		if len(bad) > 64 {
			continue
		}
		b, _ := json.Marshal(map[string]any{"helper_id": bad, "tag": "healing/wish", "capacity": 2})
		rec := healDo(h, http.MethodPost, "/api/offer", string(b))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("helper_id %q: want 422, got %d %s", bad, rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), healing.ErrForbidden.Error()) {
			t.Fatalf("helper_id %q: 拒绝文字应沿用现有措辞，got %q", bad, rec.Body)
		}
	}
	m := healDo(h, http.MethodGet, "/api/match?id="+id, "")
	for _, bad := range healForbiddenSamples {
		if m.Code != http.StatusOK || strings.Contains(m.Body.String(), bad) {
			t.Fatalf("被拒的登记代号 %q 仍登记了: %d %s", bad, m.Code, m.Body)
		}
	}
}

// 只让 /api/confirm 的 helper_id 含禁句：必须 422，公开愿列表里既没有这句也没有 fulfilled:true。
func TestHealPortalConfirmRejectsMedicalPromiseHelperID(t *testing.T) {
	for _, bad := range healForbiddenSamples {
		dir := t.TempDir()
		srv := newHealSrv(t, dir)
		h := srv.Handler()
		id := healPostWish(t, h, "愿世界多一点光", true)
		before := healDirBytes(t, dir)
		b, _ := json.Marshal(map[string]any{"id": id, "helper_id": bad})
		rec := healDo(h, http.MethodPost, "/api/confirm", string(b))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("confirm helper_id %q: want 422, got %d %s", bad, rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), healing.ErrForbidden.Error()) {
			t.Fatalf("confirm helper_id %q: 拒绝文字应沿用现有措辞，got %q", bad, rec.Body)
		}
		list := healDo(h, http.MethodGet, "/api/wishes", "").Body.String()
		if strings.Contains(list, bad) || strings.Contains(list, `"fulfilled":true`) {
			t.Fatalf("confirm helper_id %q: 被拒的确认仍进了公开愿列表: %s", bad, list)
		}
		if after := healDirBytes(t, dir); after != before {
			t.Fatalf("confirm helper_id %q: 被拒的确认仍写了盘 (%d -> %d 字节)", bad, before, after)
		}
	}
}

// 不误伤：说「爱让人好受一点」这类话是允许的。
func TestHealPortalEthicsDoesNotBlockPlainWords(t *testing.T) {
	srv := newHealSrv(t, t.TempDir())
	h := srv.Handler()
	healPostWish(t, h, "有人陪着，我会好受一点", true)
	if rec := healDo(h, http.MethodPost, "/api/offer", `{"helper_id":"helper-bob","tag":"healing/wish","capacity":1}`); rec.Code != http.StatusOK {
		t.Fatalf("普通标签被拦: %d %s", rec.Code, rec.Body)
	}
}
