package kernel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestXYZNetZeroRTTFECRecoveryUnderBrutal25PercentPacketLoss(t *testing.T) {
	key := sha256.Sum256([]byte("xyz-net-session-key-v1"))
	// 64KB payload (e.g., an encrypted .xyz Merkle delta bundle)
	payload := bytes.Repeat([]byte("XYZ-UNIVERSAL-INTERSTELLAR-HEALING-PACKET-DATA!"), 1400)

	// Under 25% brutal packet loss, AdaptiveFECParity automatically picks R=4 stripes for K=8 data shards!
	const k = 8
	r := AdaptiveFECParity(k, 0.25)
	if r < 4 {
		t.Fatalf("expected adaptive R>=4 under 25%% loss, got %d", r)
	}
	// Clean link (0% loss) must drop FEC overhead to 0!
	if rClean := AdaptiveFECParity(k, 0.0); rClean != 0 {
		t.Fatalf("expected 0 FEC overhead on clean link, got %d", rClean)
	}

	tEnc := time.Now()
	packets, err := EncodeFECBlock(key, 1, payload, k, r)
	encDur := time.Since(tEnc)
	if err != nil {
		t.Fatalf("encode fec: %v", err)
	}

	// Simulate BRUTAL 25% packet destruction in flight (destroy 3 out of 12 packets: data shards 0, 1, 2!)
	// Traditional QUIC/HY2 would stall a full RTT waiting for retransmission!
	var surviving []XYZPacket
	dropped := 0
	for i, pkt := range packets {
		if i == 0 || i == 1 || i == 2 {
			dropped++
			continue
		}
		surviving = append(surviving, pkt)
	}

	tDec := time.Now()
	recoveredPayload, recoveredShards, err := DecodeFECBlock(key, surviving)
	decDur := time.Since(tDec)
	if err != nil {
		t.Fatalf("0-RTT FEC decode failed: %v", err)
	}
	if recoveredShards != dropped {
		t.Fatalf("expected %d shards recovered in 0-RTT, got %d", dropped, recoveredShards)
	}
	if !bytes.Equal(recoveredPayload, payload) {
		t.Fatalf("CRITICAL: recovered payload does not match original byte-for-byte!")
	}

	// Tamper 1 bit in a surviving packet -> AES-256-GCM MUST reject fail-closed!
	surviving[0].Ciphertext[0] ^= 0x01
	if _, _, err := DecodeFECBlock(key, surviving); err == nil {
		t.Fatalf("CRITICAL: 1-bit wire tamper was NOT rejected!")
	}

	t.Logf("XYZ-NET 0-RTT FEC TRANSPORT (64KB, 25%% brutal packet loss): encode=%v | 0-RTT decode=%v | dropped=%d/%d shards -> 100%% recovered (0 retransmissions, 1-bit wire tamper=REJECTED)",
		encDur, decDur, dropped, len(packets))
}

func TestXYZNetRealOSUDPSocketWith25PercentDrop(t *testing.T) {
	// Bind a REAL OS UDP socket on 127.0.0.1:0 (same datagram path used on a live VPS!)
	srvAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("resolve udp: %v", err)
	}
	srv, err := net.ListenUDP("udp", srvAddr)
	if err != nil {
		t.Skipf("UDP bind blocked by sandbox: %v", err)
	}
	defer srv.Close()

	cli, err := net.DialUDP("udp", nil, srv.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Skipf("UDP dial blocked by sandbox: %v", err)
	}
	defer cli.Close()

	key := sha256.Sum256([]byte("vps-udp-session-key"))
	payload := bytes.Repeat([]byte("REAL-UDP-VPS-0RTT-FEC!"), 200) // ~4.4KB across K=8 + R=4 UDP datagrams
	packets, err := EncodeFECBlock(key, 7, payload, 8, 4)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	// Send over REAL UDP socket while intentionally dropping 3 datagrams (25% loss!)
	for i, pkt := range packets {
		if i == 0 || i == 1 || i == 2 {
			continue // simulated brutal network drop!
		}
		var frame []byte
		hdr := make([]byte, 14)
		binary.LittleEndian.PutUint32(hdr[0:4], pkt.GroupID)
		binary.LittleEndian.PutUint16(hdr[4:6], pkt.ShardIdx)
		binary.LittleEndian.PutUint16(hdr[6:8], pkt.DataCount)
		binary.LittleEndian.PutUint16(hdr[8:10], pkt.ParityCnt)
		binary.LittleEndian.PutUint32(hdr[10:14], pkt.OrigLen)
		frame = append(hdr, pkt.Ciphertext...)
		if _, err := cli.Write(frame); err != nil {
			t.Fatalf("udp write: %v", err)
		}
	}

	_ = srv.SetReadDeadline(time.Now().Add(2 * time.Second))
	var recv []XYZPacket
	buf := make([]byte, 65535)
	for len(recv) < len(packets)-3 {
		n, _, err := srv.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("udp read: %v", err)
		}
		ct := make([]byte, n-14)
		copy(ct, buf[14:n])
		recv = append(recv, XYZPacket{
			GroupID:    binary.LittleEndian.Uint32(buf[0:4]),
			ShardIdx:   binary.LittleEndian.Uint16(buf[4:6]),
			DataCount:  binary.LittleEndian.Uint16(buf[6:8]),
			ParityCnt:  binary.LittleEndian.Uint16(buf[8:10]),
			OrigLen:    binary.LittleEndian.Uint32(buf[10:14]),
			Ciphertext: ct,
		})
	}

	got, recCnt, err := DecodeFECBlock(key, recv)
	if err != nil || recCnt != 3 || !bytes.Equal(got, payload) {
		t.Fatalf("real UDP 0-RTT FEC failed: rec=%d err=%v", recCnt, err)
	}
	t.Logf("REAL OS UDP SOCKET 0-RTT FEC: sent=%d/%d datagrams (3 dropped=25%% loss) -> 100%% recovered over real UDP!", len(recv), len(packets))
}
