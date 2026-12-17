package kernel

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// WallPulse 是"外面那个数"的只读读数：满 24 小时没收到真人心的愿有几颗。
// 只认三列（id、时间、心数），其余列（含愿文位置）一律不读不存。
// 口径与 R/memory-os 里 zero_human.py 一致：年龄严格大于 24 小时才算"满"，
// 且 心数 - XYZ 自己送的心数 <= 0 才算"没收到真人心"。
type WallPulse struct {
	Total      int // 读到的有效行数
	Waiting    int // 满 24 小时、没有真人心的条数
	OnlyXYZ    int // Waiting 里，只有 XYZ 自己的心的条数
	NoneAtAll  int // Waiting 里，一颗心都没有的条数
	BadRows    int // 判不了的行（id 不对、时间读不出、心数不是整数）
	DayWindow  time.Duration
	NowUnixMs  int64
	UsedSentBy bool // 是否带了 XYZ 送心账
}

const wallPulseDay = 24 * time.Hour

// wallPulseMs 把数字时间读成毫秒：>=1e11 当毫秒，否则当秒；字符串可为纯数字或 RFC3339（无时区按 UTC）。
func wallPulseMs(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n <= 0 {
			return 0, false
		}
		if n < 100_000_000_000 {
			n *= 1000
		}
		return n, true
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

func wallPulseValidID(id string) bool {
	return len(id) == 12 // 与公开墙快照里 id 的长度一致；表头、空行因此自然被跳过
}

// ReadXYZSentCounts 读 XYZ 自己送心的账（列：id、时刻、心status；200 或 SENT 算送出），返回 id→次数。
// 账缺失时返回空表（视作没有 XYZ 送过的心）。
func ReadXYZSentCounts(path string) (map[string]int, error) {
	out := map[string]int{}
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		c := strings.Split(sc.Text(), "\t")
		if len(c) < 3 || !wallPulseValidID(c[0]) {
			continue
		}
		if st := strings.TrimSpace(c[2]); st == "200" || st == "SENT" {
			out[c[0]]++
		}
	}
	return out, sc.Err()
}

// ComputeWallPulse 读账（制表符分隔；每行前三列＝id、时间、心数；无表头或有表头都行）。
// sent 可为 nil；nowMs 为判定时刻（毫秒）。
func ComputeWallPulse(ledgerPath string, sent map[string]int, nowMs int64) (WallPulse, error) {
	wp := WallPulse{DayWindow: wallPulseDay, NowUnixMs: nowMs, UsedSentBy: sent != nil}
	f, err := os.Open(ledgerPath)
	if err != nil {
		return wp, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	dayMs := wallPulseDay.Milliseconds()
	for sc.Scan() {
		line := sc.Text()
		c := strings.SplitN(line, "\t", 4) // 只取前三列，第四列起（含任何文字）不碰
		if len(c) < 3 {
			if strings.TrimSpace(line) != "" {
				wp.BadRows++
			}
			continue
		}
		id := c[0]
		if !wallPulseValidID(id) {
			if strings.TrimSpace(line) != "" {
				wp.BadRows++
			}
			continue
		}
		at, ok := wallPulseMs(c[1])
		h, herr := strconv.Atoi(strings.TrimSpace(c[2]))
		if !ok || herr != nil || h < 0 {
			wp.BadRows++
			continue
		}
		wp.Total++
		if nowMs-at <= dayMs {
			continue
		}
		s := sent[id]
		if h <= s {
			wp.Waiting++
			if s > 0 {
				wp.OnlyXYZ++
			} else {
				wp.NoneAtAll++
			}
		}
	}
	return wp, sc.Err()
}
