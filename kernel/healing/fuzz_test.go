package healing

import "testing"

func FuzzEthicsCheck(f *testing.F) {
	f.Add("希望今晚睡个安稳觉")
	f.Add("爱能" + "治病")
	f.Add("爱 能 治 病")
	f.Add("love cures cancer")
	f.Add("被看见让人好受一点")
	f.Fuzz(func(t *testing.T, text string) {
		_ = EthicsCheck(text)
		// Invariant: inserting spaces/punctuation into a canonical forbidden phrase must still be blocked.
		if err := EthicsCheck("爱 · 能 · 治 · 病 " + text); err == nil {
			t.Fatalf("EthicsCheck failed to block obfuscated forbidden phrase with suffix %q", text)
		}
	})
}
