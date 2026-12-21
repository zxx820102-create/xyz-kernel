package main

import "testing"

func TestHumanConceptRecallBridgesMultiCharCJKAndEverydayPhrases(t *testing.T) {
	cases := []struct {
		name  string
		query string
		doc   string
	}{
		{"sleep_3char_to_insomnia", "睡不着", "昨晚失眠到凌晨三点，记录一下呼吸节律"},
		{"insomnia_to_3char_sleep", "insomnia", "最近总是睡不着，试着写下担忧"},
		{"emotion_sad_to_anxiety", "难过", "那段低谷期很焦虑，后来慢慢走出来了"},
		{"stuck_3char_to_error", "打不开", "双击安装包报错，已改成 Start-XYZ.command"},
		{"new_pc_3char_to_sync", "换电脑", "把加密卷放进同步盘前先跑一遍冲突扫描"},
		{"decision_to_commitment", "约定", "星期六十点北门看树的最终决定"},
		{"continuity_to_handoff", "接力", "跨窗口 handoff 必须核对最新存档行数"},
	}
	for _, tc := range cases {
		if score := scoreFuzzyMatch(tc.query, tc.doc); score <= 0 {
			t.Errorf("%s: query=%q failed to recall doc=%q (score=%v)", tc.name, tc.query, tc.doc, score)
		}
	}
	// Unrelated query must still score 0 (no false positives).
	if score := scoreFuzzyMatch("睡不着", "量子力学与超导材料实验记录"); score != 0 {
		t.Errorf("unrelated doc should score 0, got %v", score)
	}
}
