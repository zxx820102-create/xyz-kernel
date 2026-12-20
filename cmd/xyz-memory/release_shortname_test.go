package main

import (
	"os"
	"strings"
	"testing"
)

// 发布产物多出 xyz 名（不删 xyz-memory）：release.yml 复制出同字节的 xyz-<平台>，门禁比对两者一致，
// 并确认以 xyz 启动时用法写 xyz；离线包里 xyz 指向 xyz-memory。
func TestReleaseShipsShortName(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	wf := read("../../.github/workflows/release.yml")
	for _, want := range []string{
		`for f in dist/xyz-memory-*; do cp "$f" "dist/xyz-${f#dist/xyz-memory-}"; done`,
		`cmp -s "$f" "dist/xyz-${f#dist/xyz-memory-}"`,
		"usage: xyz COMMAND",
		"-o dist/xyz-memory-linux-amd64 ./cmd/xyz-memory", // 旧名照旧
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("release.yml lacks %q", want)
		}
	}
	if strings.Index(wf, "cp \"$f\" \"dist/xyz-") > strings.Index(wf, "sha256sum * > SHA256SUMS.txt") {
		t.Error("xyz copies must be made before SHA256SUMS.txt so they are listed")
	}
	bundle := read("../../scripts/release_bundle.sh")
	for _, want := range []string{`ln -s xyz-memory "$STAGE/xyz"`, `cp "$STAGE/$BIN_NAME" "$STAGE/xyz.exe"`} {
		if !strings.Contains(bundle, want) {
			t.Errorf("release_bundle.sh lacks %q", want)
		}
	}
}
