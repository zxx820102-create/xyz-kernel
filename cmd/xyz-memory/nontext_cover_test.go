package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

// Each prefix only counts together with its structure; NUL-free inputs reach
// every branch here, unlike real files, which usually carry NUL bytes first.
func TestMediaMagicNeedsStructure(t *testing.T) {
	for _, s := range []string{"RIFF\x7f\x7f\x7f\x7fWAVE", "RIFF\x01\x01\x01\x01AVI ", "GIF89a\x01", "\x89PNG\r\n", "ID3\x04", "OggS\x01", "fLaC\x80", "#!AMR\n\x3c", "\x02#!SILK_V3", "\x00\x00\x00\x20ftypM4A ", "fLaC\x00"} {
		if !mediaMagic([]byte(s)) {
			t.Errorf("%q: want media", s)
		}
	}
	for _, s := range []string{"RIFF 是一种容器", "ID3 标签", "OggS 页", "fLaC 是无损格式", "GIF 动图很好玩", "#!AMR 是什么", "ID3标签", "OggS页头", "fLaC格式", "fLaC\x01", "MP4 ftyp 盒子", "ID3\n笔记", "ID3\r\n笔记", "OggS\t页头", "OggS\n页头", ""} {
		if mediaMagic([]byte(s)) {
			t.Errorf("%q: want text", s)
		}
	}
}

func TestNonTextErrorPaths(t *testing.T) {
	f := newForgetFixture(t)
	bad := f.key
	bad[0] ^= 1
	if err := runScanGarbled(f.dir, bad, &bytes.Buffer{}); err == nil {
		t.Fatal("scan-garbled accepted a wrong key")
	}
	g := makeRecord("voice", strings.Repeat("d", 64), "file:v.wav", "note", browserText(fakeWAV()))
	if _, _, _, err := ingestRecordsToDir(f.dir, f.key, []record{g}, 3); err != nil {
		t.Fatal(err)
	}
	if err := runScanGarbled(f.dir, f.key, failingWriter{}); err == nil {
		t.Fatal("scan-garbled hid a write error")
	}
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "v.wav"), fakeWAV(), 0o600)
	if err := importFolderToDir(vaultRef{dir: f.dir}, src, "text", f.key, failingWriter{}); err == nil || errors.Is(err, errFormat) {
		t.Fatalf("import-folder hid a write error: %v", err)
	}
	if _, err := forgetVolumeEmpty(filepath.Join(f.dir, "vol-missing.xyze"), f.key); err == nil {
		t.Fatal("missing volume read as empty")
	}
	notVault := filepath.Join(t.TempDir(), "vol-x.xyze")
	if err := seal(notVault, f.key, []byte("[]")); err != nil {
		t.Fatal(err)
	}
	if _, err := forgetVolumeEmpty(notVault, f.key); err == nil {
		t.Fatal("non-vault payload read as empty")
	}
	stage := filepath.Join(f.dir, ".xyz-forget")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	vol := f.volumes(t)[0]
	if err := seal(filepath.Join(stage, filepath.Base(vol)), bad, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareForgetPlan(stage, f.key, []string{vol}); err == nil {
		t.Fatal("plan accepted a stand-in sealed under another key")
	}
}
