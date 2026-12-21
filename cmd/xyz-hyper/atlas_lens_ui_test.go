package main

import (
	"strings"
	"testing"
)

// 页面只说读到的：不许出现没做到的「写回」「入基因」，也不许丢掉对 r.ok 与「未读取」的处理。
func TestLensOverlayOnlySaysWhatItReads(t *testing.T) {
	for _, bad := range []string{"已入基因", "写回基因", "生命进化闭环", "进化闭环", "自然选择", "健康"} {
		if strings.Contains(liveEvolutionLensOverlayHTML, bad) {
			t.Errorf("页面里不该出现 %q", bad)
		}
	}
	for _, want := range []string{"r.ok", "未读取", "没有写回", "不是读数", "Escape", "aria-label"} {
		if !strings.Contains(liveEvolutionLensOverlayHTML, want) {
			t.Errorf("页面里缺 %q", want)
		}
	}
}
