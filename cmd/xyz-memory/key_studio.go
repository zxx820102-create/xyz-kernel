package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

type heirloomCard struct {
	Index int    `json:"index"`
	Place string `json:"place"`
	Tip   string `json:"tip"`
	Share string `json:"share"`
}

// verifyAll2Of3RecoveryPairs proves before handing shares to a person that
// losing any 1 of the 3 cards still recovers the exact active key.
func verifyAll2Of3RecoveryPairs(key [32]byte, shares [3]string) (int, bool) {
	pairs := [][2]int{{0, 1}, {0, 2}, {1, 2}}
	passed := 0
	for _, p := range pairs {
		got, err := recoverKey2Of3(shares[p[0]], shares[p[1]])
		if err != nil || subtle.ConstantTimeCompare(got[:], key[:]) != 1 {
			return passed, false
		}
		passed++
	}
	return passed, true
}

var keySplitSelfDrillFn = verifyAll2Of3RecoveryPairs

func buildHeirloomCards(shares [3]string) []heirloomCard {
	places := []struct{ place, tip string }{
		{"纸质笔记（放家里）", "手抄保存，不拍照不存网盘；单独 1 份无法解开任何东西。"},
		{"最信任的家人或朋友", "电脑丢了时：这份＋你手里另 1 份＋库文件夹的备份，运行 key-recover --key 新钥匙文件路径 --s1 第一份 --s2 第二份 --dir 库文件夹 就能找回钥匙并打开记忆；没有库的备份，钥匙也找不回。"},
		{"离线 U 盘或另一台常用设备", "3 份里任意保住 2 份，再加库文件夹的备份，就能找回钥匙并打开记忆（没有库备份连钥匙也找不回；Studio 里的演练仅校验不写回）。"},
	}
	out := make([]heirloomCard, 0, len(shares))
	for i, sh := range shares {
		p := places[i%len(places)]
		out = append(out, heirloomCard{Index: i + 1, Place: p.place, Tip: p.tip, Share: sh})
	}
	return out
}

func handleStudioKeySplit(key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOrigin(w, r) {
			return
		}
		shares, err := splitKey2Of3(key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		passed, ok := keySplitSelfDrillFn(key, shares)
		if !ok {
			http.Error(w, "key recovery self-drill failed", http.StatusInternalServerError)
			return
		}
		guideZH, guideEN := keySheetGuide()
		writeStudioJSON(w, map[string]any{
			"scheme":             "gf256-shamir-2of3",
			"guide_zh":           guideZH,
			"guide_en":           guideEN,
			"shares":             shares,
			"self_drill_ok":      true,
			"drill_pairs_passed": passed,
			"cards":              buildHeirloomCards(shares),
		})
	}
}

func handleStudioKeyVerifyRecovery(dir string, key [32]byte, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireStudioAuth(w, r, http.MethodPost, token) || !studioSameOrigin(w, r) {
			return
		}
		var req struct {
			ShareA string `json:"share_a"`
			ShareB string `json:"share_b"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		got, err := recoverKey2Of3(req.ShareA, req.ShareB)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		matched := subtle.ConstantTimeCompare(got[:], key[:]) == 1
		if matched {
			noteToday(dir, keyCheckedFile) // shown is not written down; read back from paper is
		}
		writeStudioJSON(w, map[string]bool{"matched": matched})
	}
}
