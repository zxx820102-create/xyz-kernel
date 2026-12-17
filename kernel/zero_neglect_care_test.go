package kernel

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// formatSynthesesSummary was kernel.FormatSynthesesSummary (DEAD4: one-line count string only used by this test).
func formatSynthesesSummary() string {
	syns := CanonicalInterdisciplinarySyntheses()
	return fmt.Sprintf("%d verified interdisciplinary syntheses active", len(syns))
}

func TestZeroNeglectCoverageCareForAllEdgePaths(t *testing.T) {
	// 1. FormatSynthesesSummary
	if !strings.Contains(formatSynthesesSummary(), "syntheses") {
		t.Fatalf("bad summary")
	}

	// 2. Clean-link r=0 path & error paths in xyz_transport.go
	key := sha256.Sum256([]byte("clean-link-key"))
	pkts, err := EncodeFECBlock(key, 1, []byte("clean-link-payload"), 4, 0)
	if err != nil || len(pkts) != 4 {
		t.Fatalf("r=0 encode failed: len=%d err=%v", len(pkts), err)
	}
	got, rec, err := DecodeFECBlock(key, pkts)
	if err != nil || rec != 0 || string(got) != "clean-link-payload" {
		t.Fatalf("r=0 decode failed: %q rec=%d err=%v", string(got), rec, err)
	}
	if _, _, err := DecodeFECBlock(key, pkts[1:]); err == nil {
		t.Fatalf("expected r=0 loss error")
	}
	if _, err := EncodeFECBlock(key, 1, []byte("x"), 1, 0); err == nil {
		t.Fatalf("expected bad fec params")
	}
	if _, _, err := DecodeFECBlock(key, nil); err == nil {
		t.Fatalf("expected empty packets error")
	}

	// 3. SOCKS5 IPv4, IPv6, and malformed handshake fail-closed paths
	testSOCKS5 := func(reqBytes []byte, wantTarget string, wantErr bool) {
		c, s := net.Pipe()
		done := make(chan struct{})
		var target string
		var hErr error
		go func() {
			defer close(done)
			defer s.Close()
			target, hErr = ParseSOCKS5Handshake(s)
		}()
		go func() {
			_, _ = c.Write([]byte{0x05, 0x01, 0x00})
			var auth [2]byte
			_, _ = io.ReadFull(c, auth[:])
			_, _ = c.Write(reqBytes)
			var rep [10]byte
			_, _ = io.ReadFull(c, rep[:])
			_ = c.Close()
		}()
		<-done
		if wantErr && hErr == nil {
			t.Fatalf("expected socks5 error for %x", reqBytes)
		}
		if !wantErr && (hErr != nil || target != wantTarget) {
			t.Fatalf("socks5 want %q got %q err=%v", wantTarget, target, hErr)
		}
	}
	testSOCKS5([]byte{0x05, 0x01, 0x00, 0x01, 127, 0, 0, 1, 0x01, 0xbb}, "127.0.0.1:443", false)
	ipv6Req := append([]byte{0x05, 0x01, 0x00, 0x04}, make([]byte, 15)...)
	ipv6Req = append(ipv6Req, 1, 0x00, 0x50) // ::1:80
	testSOCKS5(ipv6Req, "::1:80", false)
	testSOCKS5([]byte{0x05, 0x02, 0x00, 0x01}, "", true) // unsupported CMD=BIND (4-byte header only)
	testSOCKS5([]byte{0x05, 0x01, 0x00, 0x09}, "", true) // bad ATYP (4-byte header only)

	// 4. OpenMmapIndex & ImportPrivateEncryptedXYZ fail-closed corruption paths
	dir := t.TempDir()
	trunc := filepath.Join(dir, "trunc.midx")
	_ = os.WriteFile(trunc, []byte("short"), 0o644)
	if _, err := OpenMmapIndex(trunc, true); err == nil {
		t.Fatalf("expected truncated error")
	}
	badMagic := filepath.Join(dir, "badmagic.midx")
	_ = os.WriteFile(badMagic, bytes.Repeat([]byte("X"), mmapTableOffset+16), 0o644)
	if _, err := OpenMmapIndex(badMagic, true); err == nil {
		t.Fatalf("expected bad magic error")
	}
	if _, err := ImportPrivateEncryptedXYZ(trunc, key); err == nil {
		t.Fatalf("expected bad xyze magic error")
	}

	// 5. HomeostasisPID boundary clamping
	p := NewHomeostasisPID(10, 2, 1)
	if p.MinBits != 4 || p.MaxBits != 12 {
		t.Fatalf("unexpected pid clamp: %+v", p)
	}
}
