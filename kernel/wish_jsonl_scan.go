package kernel

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// ErrWishLogCorrupt：愿之海的公开愿日志或私密愿日志有坏行、半截尾巴或读不出来。
// 打开时报出来并拒绝启动，不静默跳过（跳过的愿再也找不回来）；不改动、不截断用户的日志，
// 修复归主人决定。
var ErrWishLogCorrupt = errors.New("愿日志损坏或读不出来，拒绝启动（文件原样未动，请先备份再修复）")

// scanWishLog 读一本 JSONL 愿日志，逐行交给 each；除"文件不存在"（空库）外，读失败、
// 坏行、没有换行结尾的半截尾巴都返回 ErrWishLogCorrupt（带文件名和行号）。
// 半截尾巴也拒绝：容忍它的话，下一次追加会直接粘在半行后面，变成中间坏行。
func scanWishLog(path string, each func(line string) error) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w：%s 读取失败：%v", ErrWishLogCorrupt, path, err)
	}
	if len(raw) == 0 {
		return nil
	}
	lines := strings.Split(string(raw), "\n")
	last := len(lines) - 1 // 以换行结尾时最后一段为空串
	for i, line := range lines {
		if line == "" {
			if i != last {
				continue
			}
			break
		}
		if i == last {
			return fmt.Errorf("%w：%s 第 %d 行没有换行结尾（可能是崩溃时写了一半）", ErrWishLogCorrupt, path, i+1)
		}
		if err := each(line); err != nil {
			return fmt.Errorf("%w：%s 第 %d 行：%v", ErrWishLogCorrupt, path, i+1, err)
		}
	}
	return nil
}
