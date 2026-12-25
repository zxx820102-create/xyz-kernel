package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// healLocal 是这台电脑上的浏览器发的同源请求；remote 写别的地址，就是局域网上的手机。
func healLocal(h http.Handler, remote, path, token, body string) *httptest.ResponseRecorder {
	r := jsonPost(path, bytes.NewBufferString(body))
	r.Host, r.RemoteAddr = defaultHealAddr, remote
	r.Header.Set("Origin", "http://"+r.Host)
	r.Header.Set(privateTokenHeader, token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

const thisMachine, aPhone = "127.0.0.1:40000", "192.168.1.9:40000"

func keepToMyself(t *testing.T, h http.Handler, remote, text string) (id, token string) {
	t.Helper()
	rec := healLocal(h, remote, "/api/wish", "", `{"text":"`+text+`","public":false}`)
	var out struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.ID == "" {
		t.Fatalf("没存下：%d %s", rec.Code, rec.Body)
	}
	return out.ID, rec.Header().Get(privateTokenHeader)
}

// 选「只给自己」存下的，写它的那个浏览器重启以后还读得回来；别人问，和问一条不存在的愿答得一样。
func TestPrivateWishReadsBackOnlyWithItsOwnToken(t *testing.T) {
	dir := t.TempDir()
	srv := newHealSrv(t, dir)
	h := srv.Handler()
	a, tokenA := keepToMyself(t, h, thisMachine, "写给自己的第一句")
	b, tokenB := keepToMyself(t, h, thisMachine, "写给自己的第二句")
	if tokenA == "" || tokenA == tokenB {
		t.Fatal("每一条私愿应有自己的凭据")
	}
	if err := srv.Shutdown(); err != nil {
		t.Fatal(err)
	}
	h = newHealSrv(t, dir).Handler()
	rec := healLocal(h, thisMachine, "/api/private", tokenA, `{"id":"`+a+`"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "写给自己的第一句") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("重启后读不回来：%d %s", rec.Code, rec.Body)
	}
	missing := healLocal(h, thisMachine, "/api/private", tokenA, `{"id":"00000000000000000000"}`)
	for name, token := range map[string]string{"没带凭据": "", "拿另一条的凭据": tokenA, "猜的": "guess"} {
		rec := healLocal(h, thisMachine, "/api/private", token, `{"id":"`+b+`"}`)
		if rec.Code != http.StatusNotFound || rec.Body.String() != missing.Body.String() {
			t.Errorf("%s：应和不存在的愿答得一样，得 %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := healLocal(h, aPhone, "/api/private", tokenA, `{"id":"`+a+`"}`); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "第一句") {
		t.Errorf("局域网上的手机不该读到私愿：%d %s", rec.Code, rec.Body)
	}
	if _, token := keepToMyself(t, h, aPhone, "手机上写的"); token != "" {
		t.Error("局域网上不该发凭据（读不回来的，页面会照实说）")
	}
	if rec := healLocal(h, thisMachine, "/api/withdraw", "", `{"id":"`+a+`"}`); rec.Code != http.StatusOK {
		t.Fatalf("删不掉：%d", rec.Code)
	}
	if rec := healLocal(h, thisMachine, "/api/private", tokenA, `{"id":"`+a+`"}`); rec.Code != http.StatusNotFound {
		t.Errorf("删掉的还读得到：%d", rec.Code)
	}
}

// 同一句话已经公开过，再选「只给自己」并不会变成私的，不能答「已加密」。
func TestPrivateRepostOfAPublicWishSaysItIsPublic(t *testing.T) {
	h := newHealSrv(t, t.TempDir()).Handler()
	healPostWish(t, h, "同一句话", true)
	rec := healLocal(h, thisMachine, "/api/wish", "", `{"text":"同一句话","public":false}`)
	if !strings.Contains(rec.Body.String(), `"public":true`) || rec.Header().Get(privateTokenHeader) != "" {
		t.Errorf("应照实说还是公开的：%s", rec.Body)
	}
}

// 以前写的、换过浏览器的：终端里一次列全；不是终端就不给明文。
func TestHealListPrivateShowsEveryWish(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	srv := newHealSrv(t, filepath.Join(home, ".xyz", "heal"))
	for _, text := range []string{"先写的", "后写的"} {
		healPostWish(t, srv.Handler(), text, false)
	}
	healPostWish(t, srv.Handler(), "公开的", true)
	if err := srv.Shutdown(); err != nil {
		t.Fatal(err)
	}
	list := func(tty bool) (int, string, string) {
		var out, errb bytes.Buffer
		code, handled := healOffline([]string{"xyz-hyper", "heal", listPrivateFlag}, &out, &errb, tty)
		if !handled {
			t.Fatal("没认出 " + listPrivateFlag)
		}
		return code, out.String(), errb.String()
	}
	code, out, errs := list(true)
	if first, second := strings.Index(out, "先写的"), strings.Index(out, "后写的"); code != 0 || first < 0 || second < first || strings.Contains(out, "公开的") || !strings.Contains(out, "共 2 条") {
		t.Errorf("应按先后列出两条私愿：%d\n%s%s", code, out, errs)
	}
	if code, out, _ := list(false); code != 2 || out != "" {
		t.Errorf("不是终端不该给明文：%d %q", code, out)
	}
	if err := os.Remove(filepath.Join(home, ".xyz", "heal", "healing.key")); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := list(true); code != 1 {
		t.Errorf("没有钥匙应退出码 1，得 %d", code)
	}
	if _, err := os.Stat(filepath.Join(home, ".xyz", "heal", "healing.key")); err == nil {
		t.Error("只是读一读，不该顺手造一把新钥匙")
	}
}
