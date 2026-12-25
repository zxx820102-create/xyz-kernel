package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

// 「只给自己」的愿怎么读回来。
//
// 进门的 cookie 会发给同一主机名的别的端口，所以光凭进得了门，不给看私愿。写下私愿的那个浏览器当场
// 拿到这一条的凭据，存在它自己的本地存储里（按端口隔开），之后逐条出示才读得到；答错和没有这条，
// 回的一模一样。凭据只发给本机、同源的请求，局域网上的手机读不回来。
// 旧的、换了浏览器的，用终端读：heal --list-private。
const (
	privateTokenHeader = "X-Warm-Self"
	listPrivateFlag    = "--list-private"
)

func (s *HealingPortalServer) privateToken(id string) string {
	mac := hmac.New(sha256.New, s.key[:])
	mac.Write([]byte("heal-private/v1\x00" + id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *HealingPortalServer) handlePrivate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localWarmRequest(r) {
		http.Error(w, "只给自己的愿，只在运行程序的那台电脑上看得到", http.StatusForbidden)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if !decodeHealJSON(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var cw core.CommonsWish
	raw, err := s.sea.ReadPrivateWish(req.ID)
	if err != nil || !hmac.Equal([]byte(r.Header.Get(privateTokenHeader)), []byte(s.privateToken(req.ID))) || json.Unmarshal(raw, &cw) != nil {
		http.Error(w, "wish not found", http.StatusNotFound)
		return
	}
	writeHealJSON(w, map[string]string{"id": cw.ID, "text": cw.Description})
}

// listPrivateWishes 把本机所有「只给自己」的愿打在终端里，读不开的如实报数。
func listPrivateWishes(dir string, stdout, stderr io.Writer, tty bool) int {
	sea, code := openPrivateSea(dir, stderr, tty)
	if sea == nil {
		return code
	}
	defer sea.Close()
	wishes, unreadable := sea.PrivateWishes()
	fmt.Fprintf(stdout, "只给自己的愿，共 %d 条（先写的在前） / Wishes kept to yourself: %d\n", len(wishes), len(wishes))
	for i, cw := range wishes {
		fmt.Fprintf(stdout, "\n%d. %s\n   id: %s\n", i+1, healPlain(cw.Description), cw.ID)
	}
	if unreadable > 0 {
		fmt.Fprintf(stderr, "heal: 另有 %d 条用现在的钥匙打不开 / %d more cannot be opened with this key\n", unreadable, unreadable)
		return 1
	}
	return 0
}
