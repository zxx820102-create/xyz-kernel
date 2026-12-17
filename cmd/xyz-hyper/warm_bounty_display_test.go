package main

import "testing"

func TestWarmBountyDisplayPrecision(t *testing.T) {
	for balance, want := range map[float64]string{0: "0.0", 70: "70.0", 1.1: "1.1", 0.0001: "0.0001", 69.9999: "69.9999", 0.3334: "0.3334"} {
		if got := warmCreditsText(balance); got != "我的可用积分："+want {
			t.Errorf("balance %v displayed as %q", balance, got)
		}
	}
}
