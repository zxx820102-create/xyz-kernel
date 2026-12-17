package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"math"
)

// XYZ-Net Transport Protocol (Consolidated onto TRUE GF(256) Cauchy Reed-Solomon MDS + AES-256-GCM):
// Deduplication & upgrade: replaced legacy striped XOR with direct delegation to RSEncodeGF256 /
// RSDecodeGF256 — LESS code, ZERO duplicate FEC logic, and now survives ANY R lost shards in ANY
// arbitrary pattern (including consecutive burst destruction) in 0 RTT!
type XYZPacket struct {
	GroupID    uint32
	ShardIdx   uint16 // 0..K-1 = systematic data shards, K..K+R-1 = GF(256) RS parity shards
	DataCount  uint16 // K
	ParityCnt  uint16 // R
	OrigLen    uint32 // exact original payload bytes of this group
	Ciphertext []byte // AES-256-GCM sealed shard payload
}

// AdaptiveFECParity computes the minimum parity shards R needed for K data shards under
// observed packet loss rate p (0% overhead on clean links; automatic armor on brutal loss links).
func AdaptiveFECParity(k int, lossRate float64) int {
	if lossRate <= 0.001 {
		return 0
	}
	r := int(math.Ceil(float64(k)*lossRate*1.8)) + 1
	if r > k {
		r = k
	}
	return r
}

func makePacketNonce(groupID uint32, shardIdx uint16) [12]byte {
	var n [12]byte
	binary.LittleEndian.PutUint32(n[0:4], groupID)
	binary.LittleEndian.PutUint16(n[4:6], shardIdx)
	n[11] = 0x58 // domain 'X'
	return n
}

func makePacketAAD(groupID uint32, shardIdx, k, r uint16, origLen uint32) [14]byte {
	var aad [14]byte
	binary.LittleEndian.PutUint32(aad[0:4], groupID)
	binary.LittleEndian.PutUint16(aad[4:6], shardIdx)
	binary.LittleEndian.PutUint16(aad[6:8], k)
	binary.LittleEndian.PutUint16(aad[8:10], r)
	binary.LittleEndian.PutUint32(aad[10:14], origLen)
	return aad
}

// EncodeFECBlock encodes payload using GF(256) Cauchy Reed-Solomon MDS (when r > 0) and seals
// every shard with hardware-accelerated AES-256-GCM authenticated encryption.
func EncodeFECBlock(key [32]byte, groupID uint32, payload []byte, k, r int) ([]XYZPacket, error) {
	if k < 2 || r < 0 || r > k {
		return nil, fmt.Errorf("ERR_BAD_FEC_PARAMS")
	}
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}

	var shards [][]byte
	origLen := len(payload)
	if r > 0 {
		shards, origLen, err = RSEncodeGF256(payload, k, r)
		if err != nil {
			return nil, err
		}
	} else {
		shardLen := (len(payload) + k - 1) / k
		if shardLen == 0 {
			shardLen = 1
		}
		shards = make([][]byte, k)
		for i := 0; i < k; i++ {
			buf := make([]byte, shardLen)
			start := i * shardLen
			if start < len(payload) {
				end := start + shardLen
				if end > len(payload) {
					end = len(payload)
				}
				copy(buf, payload[start:end])
			}
			shards[i] = buf
		}
	}

	packets := make([]XYZPacket, 0, len(shards))
	for idx, plain := range shards {
		nonce := makePacketNonce(groupID, uint16(idx))
		aad := makePacketAAD(groupID, uint16(idx), uint16(k), uint16(r), uint32(origLen))
		ct := gcm.Seal(nil, nonce[:], plain, aad[:])
		packets = append(packets, XYZPacket{
			GroupID:    groupID,
			ShardIdx:   uint16(idx),
			DataCount:  uint16(k),
			ParityCnt:  uint16(r),
			OrigLen:    uint32(origLen),
			Ciphertext: ct,
		})
	}
	return packets, nil
}

// DecodeFECBlock decrypts authenticated packets (rejecting any 1-bit tamper fail-closed) and
// reconstructs ANY missing data shards in 0 RTT via true GF(256) Cauchy Reed-Solomon MDS!
func DecodeFECBlock(key [32]byte, received []XYZPacket) ([]byte, int, error) {
	if len(received) == 0 {
		return nil, 0, fmt.Errorf("ERR_NO_PACKETS")
	}
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, 0, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, 0, err
	}

	k := int(received[0].DataCount)
	r := int(received[0].ParityCnt)
	origLen := int(received[0].OrigLen)
	groupID := received[0].GroupID

	surviving := make(map[int][]byte, len(received))
	missingData := k
	for _, pkt := range received {
		nonce := makePacketNonce(pkt.GroupID, pkt.ShardIdx)
		aad := makePacketAAD(pkt.GroupID, pkt.ShardIdx, pkt.DataCount, pkt.ParityCnt, pkt.OrigLen)
		plain, err := gcm.Open(nil, nonce[:], pkt.Ciphertext, aad[:])
		if err != nil {
			return nil, 0, fmt.Errorf("ERR_PACKET_AUTH_TAMPERED: group=%d shard=%d", groupID, pkt.ShardIdx)
		}
		idx := int(pkt.ShardIdx)
		if _, dup := surviving[idx]; !dup {
			surviving[idx] = plain
			if idx < k {
				missingData--
			}
		}
	}

	if r == 0 {
		if missingData > 0 {
			return nil, 0, fmt.Errorf("ERR_UNRECOVERABLE_LOSS: missing %d shards (r=0)", missingData)
		}
		var out []byte
		for i := 0; i < k; i++ {
			out = append(out, surviving[i]...)
		}
		if origLen > len(out) {
			return nil, 0, fmt.Errorf("ERR_BAD_ORIG_LEN")
		}
		return out[:origLen], 0, nil
	}

	out, err := RSDecodeGF256(surviving, k, r, origLen)
	if err != nil {
		return nil, 0, err
	}
	if missingData < 0 {
		missingData = 0
	}
	return out, missingData, nil
}
