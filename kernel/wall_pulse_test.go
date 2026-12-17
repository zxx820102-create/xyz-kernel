package kernel

import (
	"os"
	"path/filepath"
	"testing"
)

// 手算（NOW=1700100000000 毫秒；合成数据，见 testdata/caught-sample.tsv）：
//
//	有效 9 行，坏行 3 行（时间读不出、心数不是整数、id 不是 12 位）。
//	满 24h＝年龄严格大于 86400000ms：a6 年龄恰好 24h 不算，a7 多 1ms 算，a5 只有 2.8h 不算。
//	不带 XYZ 送心账：a1、a7、a8（秒级时间戳）、a9（ISO 时间）h=0 → 4 条。
//	带账（a2 送 2 次、a3 送 1 次、a4 送 1 次且一条 500 不算）：再加 a2、a3 → 6 条，
//	其中只有 XYZ 的心 2 条、一颗都没有 4 条；a4 还有 2 颗真人心，不算。
const wallPulseTestNow = 1700100000000

func TestWallPulseHandCalculated(t *testing.T) {
	ledger := filepath.Join("testdata", "caught-sample.tsv")
	wp, err := ComputeWallPulse(ledger, nil, wallPulseTestNow)
	if err != nil {
		t.Fatal(err)
	}
	if wp.Total != 9 || wp.BadRows != 3 || wp.Waiting != 4 {
		t.Fatalf("不带送心账：期望 总9 坏3 等4，得 %+v", wp)
	}
	sent, err := ReadXYZSentCounts(filepath.Join("testdata", "caught-sample-xyzsent.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	wp, err = ComputeWallPulse(ledger, sent, wallPulseTestNow)
	if err != nil {
		t.Fatal(err)
	}
	if wp.Total != 9 || wp.Waiting != 6 || wp.OnlyXYZ != 2 || wp.NoneAtAll != 4 || !wp.UsedSentBy {
		t.Fatalf("带送心账：期望 总9 等6 只有XYZ2 全无4，得 %+v", wp)
	}
}

func TestWallPulseNeverReadsColumnFourOnward(t *testing.T) {
	p := filepath.Join(t.TempDir(), "l.tsv")
	// 第四列放一段"愿文"：读数不变，也证明多余列不影响解析
	body := "cccccccccccc\t1700000000000\t0\t这是一段不该被读的愿文\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	wp, err := ComputeWallPulse(p, nil, wallPulseTestNow)
	if err != nil || wp.Total != 1 || wp.Waiting != 1 {
		t.Fatalf("得 %+v err=%v", wp, err)
	}
}

func TestWallPulseMissingLedgerIsError(t *testing.T) {
	if _, err := ComputeWallPulse(filepath.Join(t.TempDir(), "nope.tsv"), nil, wallPulseTestNow); err == nil {
		t.Fatal("账不存在必须报错，不能当 0")
	}
}
