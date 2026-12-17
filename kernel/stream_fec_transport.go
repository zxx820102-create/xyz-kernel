package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"sort"
)

// StreamFECChunkSize is the default per-group payload size (32 KiB) so arbitrarily large .xyz
// capsules stream smoothly over UDP/WAN with bounded memory and 0-RTT Reed-Solomon MDS recovery.
const StreamFECChunkSize = 32 * 1024

// EncodeFECStream upgrades our streaming transport to TRUE GF(256) Cauchy Reed-Solomon MDS
// Erasure Coding + AES-256-GCM authenticated encryption (paired with X25519 PFS session keys):
//   - Survives ANY R lost shards out of K+R in ANY pattern — including consecutive burst loss!
//   - Zero head-of-line blocking across independent 32KB groups.
func EncodeFECStream(key [32]byte, payload []byte, chunkSize, k int, lossRate float64) ([]XYZPacket, int, error) {
	if chunkSize <= 0 {
		chunkSize = StreamFECChunkSize
	}
	r := AdaptiveFECParity(k, lossRate)
	if r < 1 {
		r = 1 // guarantee at least 1 RS MDS parity shard on streaming WAN links
	}
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, 0, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, 0, err
	}

	encodeGroup := func(groupID uint32, chunk []byte) ([]XYZPacket, error) {
		shards, origLen, err := RSEncodeGF256(chunk, k, r)
		if err != nil {
			return nil, err
		}
		out := make([]XYZPacket, 0, k+r)
		for idx := 0; idx < k+r; idx++ {
			nonce := makePacketNonce(groupID, uint16(idx))
			var aad [14]byte
			binary.LittleEndian.PutUint32(aad[0:4], groupID)
			binary.LittleEndian.PutUint16(aad[4:6], uint16(idx))
			binary.LittleEndian.PutUint16(aad[6:8], uint16(k))
			binary.LittleEndian.PutUint16(aad[8:10], uint16(r))
			binary.LittleEndian.PutUint32(aad[10:14], uint32(origLen))
			ct := gcm.Seal(nil, nonce[:], shards[idx], aad[:])
			out = append(out, XYZPacket{
				GroupID:    groupID,
				ShardIdx:   uint16(idx),
				DataCount:  uint16(k),
				ParityCnt:  uint16(r),
				OrigLen:    uint32(origLen),
				Ciphertext: ct,
			})
		}
		return out, nil
	}

	if len(payload) == 0 {
		pkts, err := encodeGroup(0, []byte{})
		return pkts, 1, err
	}
	var all []XYZPacket
	groupID := uint32(0)
	for off := 0; off < len(payload); off += chunkSize {
		end := off + chunkSize
		if end > len(payload) {
			end = len(payload)
		}
		pkts, err := encodeGroup(groupID, payload[off:end])
		if err != nil {
			return nil, int(groupID), err
		}
		all = append(all, pkts...)
		groupID++
	}
	return all, int(groupID), nil
}

// DecodeFECStream decrypts authenticated packets (rejecting any tampered packet fail-closed)
// and reconstructs EVERY group from ANY K surviving shards using true GF(256) Reed-Solomon MDS!
func DecodeFECStream(key [32]byte, received []XYZPacket, expectedGroups int) ([]byte, int, error) {
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, 0, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, 0, err
	}

	byGroup := make(map[uint32][]XYZPacket, expectedGroups)
	for _, pkt := range received {
		byGroup[pkt.GroupID] = append(byGroup[pkt.GroupID], pkt)
	}
	if len(byGroup) < expectedGroups {
		return nil, 0, fmt.Errorf("ERR_MISSING_STREAM_GROUPS: got %d want %d", len(byGroup), expectedGroups)
	}
	ids := make([]uint32, 0, len(byGroup))
	for id := range byGroup {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	var out []byte
	totalRecovered := 0
	for _, id := range ids {
		gPkts := byGroup[id]
		if len(gPkts) == 0 {
			return nil, totalRecovered, fmt.Errorf("ERR_EMPTY_GROUP:%d", id)
		}
		k := int(gPkts[0].DataCount)
		r := int(gPkts[0].ParityCnt)
		origLen := int(gPkts[0].OrigLen)

		surviving := make(map[int][]byte, len(gPkts))
		missingData := k
		for _, pkt := range gPkts {
			nonce := makePacketNonce(pkt.GroupID, pkt.ShardIdx)
			var aad [14]byte
			binary.LittleEndian.PutUint32(aad[0:4], pkt.GroupID)
			binary.LittleEndian.PutUint16(aad[4:6], pkt.ShardIdx)
			binary.LittleEndian.PutUint16(aad[6:8], pkt.DataCount)
			binary.LittleEndian.PutUint16(aad[8:10], pkt.ParityCnt)
			binary.LittleEndian.PutUint32(aad[10:14], pkt.OrigLen)
			plain, err := gcm.Open(nil, nonce[:], pkt.Ciphertext, aad[:])
			if err != nil {
				return nil, totalRecovered, fmt.Errorf("ERR_STREAM_PACKET_TAMPERED: group=%d shard=%d", id, pkt.ShardIdx)
			}
			idx := int(pkt.ShardIdx)
			if _, dup := surviving[idx]; !dup {
				surviving[idx] = plain
				if idx < k {
					missingData--
				}
			}
		}
		block, err := RSDecodeGF256(surviving, k, r, origLen)
		if err != nil {
			return nil, totalRecovered, fmt.Errorf("group %d: %w", id, err)
		}
		out = append(out, block...)
		if missingData > 0 {
			totalRecovered += missingData
		}
	}
	return out, totalRecovered, nil
}
