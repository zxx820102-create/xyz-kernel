package capsule

import "testing"

func FuzzDecodeAndVerifyBytes(f *testing.F) {
	f.Add([]byte{})
	f.Add(Magic[:])
	f.Add([]byte("XYZ2\x00\x00\x00\x02not-valid-capsule-payload"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		c, err := DecodeAndVerifyBytes(raw)
		if err == nil {
			if c.FormatVersion != FormatVersionV2 {
				t.Fatalf("accepted unexpected format version %q", c.FormatVersion)
			}
			if c.RootMerkleHex != ComputeRootV2(c.Branches) {
				t.Fatalf("accepted capsule with mismatched root merkle")
			}
		}
	})
}
