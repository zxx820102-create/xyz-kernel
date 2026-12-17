package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

const receiptsRootEnv = "XYZ_RECEIPTS_ROOT"

// 账目录里约定的两个文件名（XYZ_RECEIPTS_ROOT 指向目录时用；指向文件时直接当愿账）。
const (
	receiptsLedgerName = "caught-snapshot.tsv"
	receiptsSentName   = "xyz-sent.tsv"
)

// wallPulseLine 是 heal 页与命令行共用的一行读数："还在等的愿：N" 或 "还在等的愿：未接入"。
// 未设置环境变量、账不存在都显示"未接入"，而不是 0；账读不了显示"读不了"。
func wallPulseLine() string {
	root := os.Getenv(receiptsRootEnv)
	if root == "" {
		return "还在等的愿：未接入"
	}
	ledger, sentPath := root, ""
	if st, err := os.Stat(root); err == nil && st.IsDir() {
		ledger = filepath.Join(root, receiptsLedgerName)
		sentPath = filepath.Join(root, receiptsSentName)
	}
	wp, err := loadWallPulse(ledger, sentPath, time.Now().UnixMilli())
	switch {
	case err == nil:
		return "还在等的愿：" + strconv.Itoa(wp.Waiting)
	case errors.Is(err, os.ErrNotExist):
		return "还在等的愿：未接入"
	default:
		return "还在等的愿：读不了"
	}
}

func loadWallPulse(ledger, sentPath string, nowMs int64) (core.WallPulse, error) {
	var sent map[string]int
	if sentPath != "" {
		if m, err := core.ReadXYZSentCounts(sentPath); err == nil {
			sent = m
		} else if !errors.Is(err, os.ErrNotExist) {
			return core.WallPulse{}, err
		}
	}
	return core.ComputeWallPulse(ledger, sent, nowMs)
}

// cmdWallPulse：xyz-hyper wall-pulse --ledger <tsv> [--sent <tsv>] [--now <毫秒>]
// 只读。只用账里的 id、时间、心数三列；愿文不读。
func cmdWallPulse(args []string) {
	ledger, sentPath, nowMs := "", "", time.Now().UnixMilli()
	for i := 2; i < len(args); i++ {
		next := func() string {
			if i+1 >= len(args) {
				fmt.Fprintf(os.Stderr, "%s 后面缺参数\n", args[i])
				os.Exit(2)
			}
			i++
			return args[i]
		}
		switch args[i] {
		case "--ledger":
			ledger = next()
		case "--sent":
			sentPath = next()
		case "--now":
			n, err := strconv.ParseInt(next(), 10, 64)
			if err != nil {
				fmt.Fprintln(os.Stderr, "--now 要毫秒整数")
				os.Exit(2)
			}
			nowMs = n
		default:
			fmt.Fprintf(os.Stderr, "未知参数 %q\n用法：xyz-hyper wall-pulse --ledger <tsv> [--sent <tsv>] [--now <ms>]\n", args[i])
			os.Exit(2)
		}
	}
	if ledger == "" {
		fmt.Fprintln(os.Stderr, "用法：xyz-hyper wall-pulse --ledger <tsv> [--sent <tsv>] [--now <ms>]")
		os.Exit(2)
	}
	wp, err := loadWallPulse(ledger, sentPath, nowMs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "wall-pulse 读账失败：%v\n", err)
		os.Exit(1)
	}
	fmt.Print(formatWallPulse(wp))
}

func formatWallPulse(wp core.WallPulse) string {
	return fmt.Sprintf("还在等的愿：%d（共 %d 颗有效，坏行 %d；其中只有 XYZ 的心 %d、一颗都没有 %d；满 24 小时按严格大于算）\n",
		wp.Waiting, wp.Total, wp.BadRows, wp.OnlyXYZ, wp.NoneAtAll)
}
