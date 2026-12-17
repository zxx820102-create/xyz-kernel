package kernel

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
)

// SOCKS5LocalBridge implements a minimalist, zero-dependency RFC 1928 SOCKS5 handshake &
// bidirectional stream relay designed for ZERO side effects on host networking:
//   - NEVER modifies macOS/Windows/Linux system proxy settings, routing tables, or DNS.
//   - Binds ONLY to explicit localhost port (e.g., 127.0.0.1:10808) when user invokes it.
//   - Instant 0-residue revert: stopping the process immediately releases the port;
//     existing Shadowrocket / VPN / ISP connections remain 100% untouched at all times.
const (
	socks5Ver        = 0x05
	socks5AuthNone   = 0x00
	socks5CmdConnect = 0x01
	socks5AtypIPv4   = 0x01
	socks5AtypDomain = 0x03
	socks5AtypIPv6   = 0x04
	socks5RepSuccess = 0x00
	socks5RepFailure = 0x01
)

func readSOCKS5TargetHost(conn net.Conn, atyp byte) (string, error) {
	switch atyp {
	case socks5AtypIPv4:
		var ip [4]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return "", err
		}
		return net.IP(ip[:]).String(), nil
	case socks5AtypDomain:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return "", err
		}
		dom := make([]byte, int(l[0]))
		if _, err := io.ReadFull(conn, dom); err != nil {
			return "", err
		}
		return string(dom), nil
	case socks5AtypIPv6:
		var ip [16]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return "", err
		}
		return net.IP(ip[:]).String(), nil
	default:
		_, _ = conn.Write([]byte{socks5Ver, socks5RepFailure, 0, socks5AtypIPv4, 0, 0, 0, 0, 0, 0})
		return "", fmt.Errorf("ERR_SOCKS5_BAD_ATYP:%d", atyp)
	}
}

// ParseSOCKS5Handshake performs RFC 1928 greeting + CONNECT request parsing over any net.Conn,
// returning the requested "host:port" target. Fail-closed on unsupported versions/commands.
func ParseSOCKS5Handshake(conn net.Conn) (string, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return "", fmt.Errorf("ERR_SOCKS5_GREETING_READ: %w", err)
	}
	if hdr[0] != socks5Ver {
		return "", fmt.Errorf("ERR_SOCKS5_BAD_VER:%d", hdr[0])
	}
	if hdr[1] == 0 {
		return "", fmt.Errorf("ERR_SOCKS5_NO_METHODS")
	}
	methods := make([]byte, int(hdr[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return "", err
	}
	if _, err := conn.Write([]byte{socks5Ver, socks5AuthNone}); err != nil {
		return "", err
	}

	var req [4]byte
	if _, err := io.ReadFull(conn, req[:]); err != nil {
		return "", fmt.Errorf("ERR_SOCKS5_REQ_READ: %w", err)
	}
	if req[0] != socks5Ver || req[1] != socks5CmdConnect {
		_, _ = conn.Write([]byte{socks5Ver, socks5RepFailure, 0, socks5AtypIPv4, 0, 0, 0, 0, 0, 0})
		return "", fmt.Errorf("ERR_SOCKS5_UNSUPPORTED_CMD:%d", req[1])
	}
	host, err := readSOCKS5TargetHost(conn, req[3])
	if err != nil {
		return "", err
	}

	var portBuf [2]byte
	if _, err := io.ReadFull(conn, portBuf[:]); err != nil {
		return "", err
	}
	port := binary.BigEndian.Uint16(portBuf[:])

	// Reply: success (bound 0.0.0.0:0)
	if _, err := conn.Write([]byte{socks5Ver, socks5RepSuccess, 0, socks5AtypIPv4, 0, 0, 0, 0, 0, 0}); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:%d", host, port), nil
}

// RelaySOCKS5WithDialer handles one client connection end-to-end using an injected dialer
// (so Shadowrocket/browser traffic can be routed through XYZ-Net OR cleanly tested offline).
func RelaySOCKS5WithDialer(client net.Conn, dialFn func(target string) (net.Conn, error)) error {
	target, err := ParseSOCKS5Handshake(client)
	if err != nil {
		return err
	}
	upstream, err := dialFn(target)
	if err != nil {
		return err
	}
	defer upstream.Close()

	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(upstream, client)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		done <- struct{}{}
	}()
	<-done
	return nil
}
