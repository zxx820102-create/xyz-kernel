package kernel

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
)

func TestZeroSideEffectSOCKS5HandshakeAndStreamRelay(t *testing.T) {
	// Simulate Shadowrocket / Browser <-> local xyz-hyper SOCKS5 <-> upstream tunnel over net.Pipe
	// (0 OS network mutations, 0 impact on host routing/Shadowrocket!)
	cli, srv := net.Pipe()
	upLocal, upRemote := net.Pipe()

	var dialedTarget string
	errCh := make(chan error, 1)
	go func() {
		defer srv.Close()
		errCh <- RelaySOCKS5WithDialer(srv, func(target string) (net.Conn, error) {
			dialedTarget = target
			return upLocal, nil
		})
	}()

	// Mock upstream echo server (represents VPS endpoint)
	go func() {
		defer upRemote.Close()
		buf := make([]byte, 64)
		n, err := upRemote.Read(buf)
		if err == nil {
			_, _ = upRemote.Write(append([]byte("VPS_ECHO:"), buf[:n]...))
		}
	}()

	// 1. Send RFC 1928 SOCKS5 greeting
	_, _ = cli.Write([]byte{0x05, 0x01, 0x00})
	var authRep [2]byte
	if _, err := io.ReadFull(cli, authRep[:]); err != nil || authRep != [2]byte{0x05, 0x00} {
		t.Fatalf("bad auth reply: %v err=%v", authRep, err)
	}

	// 2. Send CONNECT request for "example.org:443"
	domain := "example.org"
	req := []byte{0x05, 0x01, 0x00, 0x03, byte(len(domain))}
	req = append(req, []byte(domain)...)
	var pBuf [2]byte
	binary.BigEndian.PutUint16(pBuf[:], 443)
	req = append(req, pBuf[:]...)
	_, _ = cli.Write(req)

	var connRep [10]byte
	if _, err := io.ReadFull(cli, connRep[:]); err != nil || connRep[1] != 0x00 {
		t.Fatalf("bad connect reply: %v err=%v", connRep, err)
	}

	// 3. Exchange live payload through tunnel
	_, _ = cli.Write([]byte("hello-xyz-net"))
	resp := make([]byte, 64)
	n, err := cli.Read(resp)
	if err != nil {
		t.Fatalf("read relay: %v", err)
	}
	_ = cli.Close()
	<-errCh

	if dialedTarget != "example.org:443" {
		t.Fatalf("want target example.org:443, got %q", dialedTarget)
	}
	if !bytes.Equal(resp[:n], []byte("VPS_ECHO:hello-xyz-net")) {
		t.Fatalf("unexpected relay payload: %q", string(resp[:n]))
	}
	t.Logf("ZERO-SIDE-EFFECT SOCKS5 BRIDGE PASS: target=%s | relay=%q (0 OS proxy mutations, instant revert)", dialedTarget, string(resp[:n]))
}
