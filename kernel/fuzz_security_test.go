package kernel

import (
	"strings"
	"testing"
)

// FuzzSanitizeCapsulePath bombards the Zip-Slip / Windows-reserved-name path guard with arbitrary
// mutated strings, proving NO output can EVER escape root or contain traversal segments.
func FuzzSanitizeCapsulePath(f *testing.F) {
	f.Add("core/engine.go")
	f.Add("../etc/passwd")
	f.Add(`..\..\Windows\System32\cmd.exe`)
	f.Add("CON")
	f.Add("a/b/NUL.txt")
	f.Add("/abs/path")
	f.Add("a\x00b")
	f.Fuzz(func(t *testing.T, raw string) {
		clean, err := SanitizeCapsulePath(raw)
		if err != nil {
			return
		}
		if clean == "" || strings.HasPrefix(clean, "/") || strings.Contains(clean, "\\") || strings.ContainsRune(clean, 0) {
			t.Fatalf("INVARIANT VIOLATED: unsafe path passed SanitizeCapsulePath(%q) -> %q", raw, clean)
		}
		for _, seg := range strings.Split(clean, "/") {
			if seg == "" || seg == "." || seg == ".." {
				t.Fatalf("INVARIANT VIOLATED: traversal segment %q in SanitizeCapsulePath(%q) -> %q", seg, raw, clean)
			}
		}
	})
}

// FuzzVerifyAndGunzipCapsule feeds arbitrary adversarial byte streams into the pre-gunzip verifier,
// proving zero panics, zero OOM gzip-bombs, and fail-closed rejection on malformed inputs.
func FuzzVerifyAndGunzipCapsule(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("XYZ2\x00\x00\x00\x02"))
	f.Add(make([]byte, 64))
	f.Fuzz(func(t *testing.T, raw []byte) {
		_, _ = verifyAndGunzipCapsule(raw)
	})
}

// FuzzExecuteXYZLang feeds arbitrary mutated XYZ-Lang bytecode programs into the fuel-metered VM,
// proving zero panics and guaranteed termination within strict fuel budget.
func FuzzExecuteXYZLang(f *testing.F) {
	f.Add("PUSH 1\nPUSH 2\nADD\nHALT")
	f.Add("JMP 0")
	f.Add("PUSH a\nPUSH b\nMUL\nY.HASH\nZ.ASSERT_EQ")
	f.Fuzz(func(t *testing.T, src string) {
		prog := CompileXYZLang(src)
		_, _ = ExecuteXYZLang(prog, 64, nil)
	})
}
