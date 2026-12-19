package chain

import "testing"

func FuzzLoadTable(f *testing.F) {
	f.Add([]byte(Header + "\n"))
	f.Add([]byte("bad\theader\n"))
	f.Add([]byte(Header + "\nZ0\tZ0-1\tA\tB\twhat\thow\t0\t1\tp\tr\tmethod\t1\t1\treason\t收\torig\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		tbl, err := Load(raw)
		if err == nil && tbl == nil {
			t.Fatal("Load returned nil table with nil error")
		}
	})
}
